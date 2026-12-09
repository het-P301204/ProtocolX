package runner

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// parseNstat reads `nstat -asz -j COUNTER…` output: {"kernel":{"TcpRetransSegs":N}}.
func parseNstat(out []byte) map[string]int64 {
	var v struct {
		Kernel map[string]int64 `json:"kernel"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil
	}
	return v.Kernel
}

// ssInfo is TCP telemetry from `ss -tin` for one established connection.
type ssInfo struct {
	Algorithm  string
	RTTMs      *float64
	MSS        int64
	CwndSegs   int64
	Unacked    int64
	RetransTot int64
	BytesAcked int64 // -1 when not reported
}

var ccNames = map[string]bool{"cubic": true, "bbr": true, "bbr2": true, "reno": true, "vegas": true, "westwood": true, "htcp": true, "dctcp": true}

// parseSS parses `ss -tin` output and returns the info line of every
// connection (the indented lines following each socket line).
func parseSS(out []byte) []ssInfo {
	var res []ssInfo
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, " ") {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		info := ssInfo{BytesAcked: -1}
		found := false
		for _, tok := range f {
			if ccNames[tok] {
				info.Algorithm = tok
				found = true
				continue
			}
			k, v, ok := strings.Cut(tok, ":")
			if !ok {
				continue
			}
			switch k {
			case "rtt":
				a, _, _ := strings.Cut(v, "/")
				if x, err := strconv.ParseFloat(a, 64); err == nil {
					info.RTTMs = &x
					found = true
				}
			case "mss":
				info.MSS, _ = strconv.ParseInt(v, 10, 64)
			case "cwnd":
				info.CwndSegs, _ = strconv.ParseInt(v, 10, 64)
				found = true
			case "unacked":
				info.Unacked, _ = strconv.ParseInt(v, 10, 64)
			case "bytes_acked":
				info.BytesAcked, _ = strconv.ParseInt(v, 10, 64)
			case "retrans":
				_, tot, _ := strings.Cut(v, "/")
				info.RetransTot, _ = strconv.ParseInt(tot, 10, 64)
			}
		}
		if found {
			res = append(res, info)
		}
	}
	return res
}

// qlogMetric is one recovery:metrics_updated record.
type qlogMetric struct {
	T             float64
	CwndBytes     *float64
	BytesInFlight *float64
	SmoothedRTTMs *float64
}

// parseQlog reads a JSON-SEQ qlog (RFC 7464 record separators) and returns
// congestion metrics and the number of recovery:packet_lost events.
func parseQlog(data []byte) (metrics []qlogMetric, lost int) {
	recs := bytes.Split(data, []byte{0x1e})
	for _, r := range recs {
		r = bytes.TrimSpace(r)
		if len(r) == 0 || r[0] != '{' {
			continue
		}
		var ev struct {
			Time float64                    `json:"time"`
			Name string                     `json:"name"`
			Data map[string]json.RawMessage `json:"data"`
		}
		if json.Unmarshal(r, &ev) != nil {
			continue
		}
		switch ev.Name {
		case "recovery:packet_lost":
			lost++
		case "recovery:metrics_updated":
			m := qlogMetric{T: ev.Time}
			get := func(k string) *float64 {
				raw, ok := ev.Data[k]
				if !ok {
					return nil
				}
				var f float64
				if json.Unmarshal(raw, &f) != nil {
					return nil
				}
				return &f
			}
			m.CwndBytes, m.BytesInFlight, m.SmoothedRTTMs = get("congestion_window"), get("bytes_in_flight"), get("smoothed_rtt")
			if m.CwndBytes != nil || m.SmoothedRTTMs != nil {
				metrics = append(metrics, m)
			}
		}
	}
	return metrics, lost
}
