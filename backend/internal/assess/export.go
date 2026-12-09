package assess

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"protocolx/internal/scanner"
)

// RiskLatticeExport is a stable, versioned JSON shape intended for optional
// import by external GRC tooling (for example RiskLattice). ProtocolX does not
// depend on any such tool.
type RiskLatticeExport struct {
	Schema      string            `json:"schema"`
	Generator   string            `json:"generator"`
	GeneratedAt time.Time         `json:"generatedAt"`
	Asset       map[string]string `json:"asset"`
	Scores      map[string]any    `json:"scores"`
	Findings    []map[string]any  `json:"findings"`
	Controls    []ControlStatus   `json:"controls"`
	Disclaimer  string            `json:"disclaimer"`
}

func scoreVal(s scanner.Score) any {
	if s.Value == nil {
		return nil
	}
	return *s.Value
}

// ToRiskLattice builds the export document.
func ToRiskLattice(a *scanner.Assessment) RiskLatticeExport {
	ex := RiskLatticeExport{Schema: "protocolx.grc-export/v1", Generator: "ProtocolX " + scanner.Version, GeneratedAt: time.Now().UTC(),
		Asset: map[string]string{"type": "https-endpoint", "identifier": a.Host, "assessmentId": a.ID, "assessedAt": a.StartedAt.Format(time.RFC3339)},
		Scores: map[string]any{
			"transportSecurity": map[string]any{"value": scoreVal(a.Scores.TransportSecurity), "coverage": a.Scores.TransportSecurity.Coverage},
			"modernisation":     map[string]any{"value": scoreVal(a.Scores.Modernisation), "coverage": a.Scores.Modernisation.Coverage},
			"privacy":           map[string]any{"value": scoreVal(a.Scores.Privacy), "coverage": a.Scores.Privacy.Coverage},
			"methodology":       MethodologyVersion,
		},
		Controls:   Controls(a),
		Disclaimer: "Technical observations from an external assessment. Control mappings indicate potential relevance only and are not compliance determinations.",
	}
	for _, f := range a.Findings {
		ex.Findings = append(ex.Findings, map[string]any{"id": f.ID, "rule": f.Rule, "title": f.Title, "severity": f.Severity,
			"category": f.Category, "confidence": f.Confidence, "controls": f.Controls, "evidence": f.Evidence,
			"recommendation": f.Recommendation, "observedAt": f.Timestamp})
	}
	return ex
}

// Markdown renders a human-readable report.
func Markdown(a *scanner.Assessment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# ProtocolX transport assessment: %s\n\n", a.Host)
	fmt.Fprintf(&b, "- Assessed: %s\n- Scanner: %s\n- Scoring: %s\n\n", a.StartedAt.Format(time.RFC1123), a.ScannerVersion, MethodologyVersion)
	b.WriteString("## Scores (custom ProtocolX methodology, not regulatory scores)\n\n| Score | Value | Coverage | Confidence |\n|---|---|---|---|\n")
	for name, s := range map[string]scanner.Score{"Transport security": a.Scores.TransportSecurity, "Protocol modernisation": a.Scores.Modernisation, "Network privacy": a.Scores.Privacy} {
		v := "insufficient coverage"
		if s.Value != nil {
			v = fmt.Sprintf("%.0f / 100", *s.Value)
		}
		fmt.Fprintf(&b, "| %s | %s | %.0f%% | %s |\n", name, v, s.Coverage*100, s.Confidence)
	}
	b.WriteString("\n## Protocols\n\n")
	fmt.Fprintf(&b, "- HTTP/1.1: %s\n- HTTP/2: %s\n- HTTP/3: %s (advertised: %v)\n", a.HTTP.H1.Status, a.HTTP.H2.Status, a.HTTP.H3.State, a.HTTP.H3.Advertised)
	if a.TLS != nil {
		fmt.Fprintf(&b, "- TLS: %s, %s, group %s, certificate verified: %v\n", a.TLS.Version, a.TLS.CipherSuite, deref(a.TLS.Group), a.TLS.Verified)
	}
	fmt.Fprintf(&b, "- ECH configuration: %s\n", a.ECH.State)
	if a.PQ != nil {
		fmt.Fprintf(&b, "- Hybrid PQ key exchange: %s\n", a.PQ.State)
	}
	b.WriteString("\n## Findings\n\n")
	if len(a.Findings) == 0 {
		b.WriteString("No findings.\n")
	}
	for _, f := range a.Findings {
		fmt.Fprintf(&b, "### [%s] %s\n\n%s\n\n- Evidence: %s\n- Expected: %s\n- Actual: %s\n- Recommendation: %s\n- Controls: %s\n\n",
			strings.ToUpper(f.Severity), f.Title, f.Observation, f.Evidence, f.Expected, f.Actual, f.Recommendation, strings.Join(f.Controls, ", "))
	}
	b.WriteString("## Limitations\n\n")
	for _, l := range a.Limitations {
		fmt.Fprintf(&b, "- %s\n", l)
	}
	return b.String()
}

// CSV renders findings as CSV.
func CSV(a *scanner.Assessment) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "rule", "severity", "category", "confidence", "title", "evidence", "recommendation", "controls"})
	for _, f := range a.Findings {
		_ = w.Write([]string{f.ID, f.Rule, f.Severity, f.Category, string(f.Confidence), f.Title, f.Evidence, f.Recommendation, strings.Join(f.Controls, ";")})
	}
	w.Flush()
	return buf.Bytes()
}

// JSON renders the assessment.
func JSON(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}
