package scanner

import (
	"time"

	"protocolx/internal/dnsx"
	"protocolx/internal/ech"
	"protocolx/internal/model"
)

// Certificate mirrors docs/API.md Certificate.
type Certificate struct {
	Subject            string   `json:"subject"`
	Issuer             string   `json:"issuer"`
	Serial             string   `json:"serial"`
	NotBefore          string   `json:"notBefore"`
	NotAfter           string   `json:"notAfter"`
	DaysRemaining      int      `json:"daysRemaining"`
	SANs               []string `json:"sans"`
	PublicKeyAlgorithm string   `json:"publicKeyAlgorithm"`
	PublicKeyBits      *int     `json:"publicKeyBits"`
	SignatureAlgorithm string   `json:"signatureAlgorithm"`
	KeyUsage           []string `json:"keyUsage"`
	ExtKeyUsage        []string `json:"extKeyUsage"`
	IsCA               bool     `json:"isCA"`
	PathLen            *int     `json:"pathLen"`
	FingerprintSHA256  string   `json:"fingerprintSHA256"`
	PEM                string   `json:"pem"`
}

// VersionSupport is one tested TLS version.
type VersionSupport struct {
	Version   string `json:"version"`
	Supported *bool  `json:"supported"`
	Note      string `json:"note,omitempty"`
}

// TLSReport mirrors docs/API.md TLSReport.
type TLSReport struct {
	Version           string           `json:"version"`
	CipherSuite       string           `json:"cipherSuite"`
	ALPN              *string          `json:"alpn"`
	Group             *string          `json:"group"`
	GroupIsHybridPQ   bool             `json:"groupIsHybridPQ"`
	ServerName        string           `json:"serverName"`
	Resumed           bool             `json:"resumed"`
	HandshakeMs       *float64         `json:"handshakeMs"`
	Chain             []Certificate    `json:"chain"`
	Verified          bool             `json:"verified"`
	VerifyError       string           `json:"verifyError,omitempty"`
	OCSPStapled       bool             `json:"ocspStapled"`
	SCTCount          int              `json:"sctCount"`
	SupportedVersions []VersionSupport `json:"supportedVersions"`
	Method            string           `json:"method"`
	ObservedAt        time.Time        `json:"observedAt"`
	Confidence        model.Confidence `json:"confidence"`
	Limitations       []string         `json:"limitations"`
	RemoteAddr        string           `json:"remoteAddr"`
}

// HTTPProbe mirrors docs/API.md HTTPProbe.
type HTTPProbe struct {
	Status     string   `json:"status"`
	Negotiated *string  `json:"negotiated"`
	StatusCode *int     `json:"statusCode"`
	ConnectMs  *float64 `json:"connectMs"`
	TLSMs      *float64 `json:"tlsMs"`
	TTFBMs     *float64 `json:"ttfbMs"`
	TotalMs    *float64 `json:"totalMs"`
	Error      string   `json:"error,omitempty"`
}

// HTTP3Probe mirrors docs/API.md HTTP3Probe.
type HTTP3Probe struct {
	HTTPProbe
	State       string   `json:"state"`
	Advertised  bool     `json:"advertised"`
	QUICVersion *string  `json:"quicVersion"`
	HandshakeMs *float64 `json:"handshakeMs"`
}

// DNSReport mirrors docs/API.md DNSReport.
type DNSReport struct {
	A          []string    `json:"a"`
	AAAA       []string    `json:"aaaa"`
	CNAME      *string     `json:"cname"`
	HTTPS      []dnsx.SVCB `json:"https"`
	Resolver   string      `json:"resolver"`
	DurationMs *float64    `json:"durationMs"`
	Error      string      `json:"error,omitempty"`
}

// ECHDiscovery mirrors docs/API.md ECHDiscovery.
type ECHDiscovery struct {
	ConfigPresent bool         `json:"configPresent"`
	Source        *string      `json:"source"`
	PublicName    *string      `json:"publicName"`
	Configs       []ech.Config `json:"configs"`
	State         string       `json:"state"`
	Note          string       `json:"note"`
}

// PQReport mirrors docs/API.md PQReport.
type PQReport struct {
	Offered              []string `json:"offered"`
	Negotiated           *string  `json:"negotiated"`
	State                string   `json:"state"`
	TLSVersion           *string  `json:"tlsVersion"`
	CertificateAlgorithm *string  `json:"certificateAlgorithm"`
	Note                 string   `json:"note"`
}

// HSTS header details.
type HSTS struct {
	Present           bool `json:"present"`
	MaxAge            *int `json:"maxAge"`
	IncludeSubDomains bool `json:"includeSubDomains"`
	Preload           bool `json:"preload"`
}

// SecurityHeaders mirrors docs/API.md SecurityHeaders.
type SecurityHeaders struct {
	Observed            bool              `json:"observed"`
	HSTS                HSTS              `json:"hsts"`
	CSP                 bool              `json:"csp"`
	XContentTypeOptions bool              `json:"xContentTypeOptions"`
	XFrameOptions       bool              `json:"xFrameOptions"`
	ReferrerPolicy      bool              `json:"referrerPolicy"`
	PermissionsPolicy   bool              `json:"permissionsPolicy"`
	Raw                 map[string]string `json:"raw"`
}

// HTTPSet groups the three protocol probes.
type HTTPSet struct {
	H1 HTTPProbe  `json:"h1"`
	H2 HTTPProbe  `json:"h2"`
	H3 HTTP3Probe `json:"h3"`
}

// Assessment mirrors docs/API.md Assessment. Findings and scores are filled
// by internal/assess.
type Assessment struct {
	ID             string          `json:"id"`
	Target         string          `json:"target"`
	Host           string          `json:"host"`
	StartedAt      time.Time       `json:"startedAt"`
	DurationMs     float64         `json:"durationMs"`
	ScannerVersion string          `json:"scannerVersion"`
	DNS            DNSReport       `json:"dns"`
	TLS            *TLSReport      `json:"tls"`
	HTTP           HTTPSet         `json:"http"`
	AltSvc         *string         `json:"altSvc"`
	Headers        SecurityHeaders `json:"headers"`
	ECH            ECHDiscovery    `json:"ech"`
	PQ             *PQReport       `json:"pq"`
	Findings       []Finding       `json:"findings"`
	Scores         Scores          `json:"scores"`
	Limitations    []string        `json:"limitations"`
	Demo           bool            `json:"demo,omitempty"`
}

// Finding mirrors docs/API.md Finding.
type Finding struct {
	ID                   string           `json:"id"`
	AssetTarget          string           `json:"assetTarget"`
	Title                string           `json:"title"`
	Observation          string           `json:"observation"`
	TestMethod           string           `json:"testMethod"`
	Evidence             string           `json:"evidence"`
	Expected             string           `json:"expected"`
	Actual               string           `json:"actual"`
	SecurityImpact       string           `json:"securityImpact"`
	BusinessImplications string           `json:"businessImplications"`
	Severity             string           `json:"severity"`
	Confidence           model.Confidence `json:"confidence"`
	Category             string           `json:"category"`
	Standards            []string         `json:"standards"`
	Controls             []string         `json:"controls"`
	Recommendation       string           `json:"recommendation"`
	Verification         string           `json:"verification"`
	Limitations          string           `json:"limitations"`
	Timestamp            time.Time        `json:"timestamp"`
	Rule                 string           `json:"rule"`
}

// Criterion is one scored item.
type Criterion struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Weight    float64  `json:"weight"`
	Points    *float64 `json:"points"`
	MaxPoints float64  `json:"maxPoints"`
	Assessed  bool     `json:"assessed"`
	Evidence  string   `json:"evidence"`
}

// Score mirrors docs/API.md Score.
type Score struct {
	Value              *float64         `json:"value"`
	Coverage           float64          `json:"coverage"`
	Confidence         model.Confidence `json:"confidence"`
	MethodologyVersion string           `json:"methodologyVersion"`
	Criteria           []Criterion      `json:"criteria"`
}

// Scores groups the three ProtocolX scores.
type Scores struct {
	TransportSecurity Score `json:"transportSecurity"`
	Modernisation     Score `json:"modernisation"`
	Privacy           Score `json:"privacy"`
}
