package assess

// Framework is a control framework referenced by technical observations.
type Framework struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Controls []Control `json:"controls"`
}

// Control is a single control reference. Descriptions are ProtocolX summaries,
// not reproductions of the standards' text.
type Control struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Mapping links a finding rule to potentially relevant controls.
type Mapping struct {
	FindingRule string   `json:"findingRule"`
	Controls    []string `json:"controls"`
}

// Frameworks referenced by ProtocolX. Mappings indicate potential relevance of
// a technical observation; they are not compliance determinations.
var Frameworks = []Framework{
	{ID: "iso27001", Name: "ISO/IEC 27001:2022 Annex A", Controls: []Control{
		{ID: "ISO27001:A.8.9", Title: "Configuration management", Description: "Secure configurations of hardware, software, services and networks are established, documented and monitored."},
		{ID: "ISO27001:A.8.20", Title: "Networks security", Description: "Networks and network devices are secured, managed and controlled."},
		{ID: "ISO27001:A.8.21", Title: "Security of network services", Description: "Security mechanisms and service levels of network services are identified and monitored."},
		{ID: "ISO27001:A.8.24", Title: "Use of cryptography", Description: "Rules for the effective use of cryptography, including key management, are defined and implemented."},
		{ID: "ISO27001:A.8.26", Title: "Application security requirements", Description: "Information security requirements are identified when developing or acquiring applications."},
	}},
	{ID: "nistcsf2", Name: "NIST Cybersecurity Framework 2.0", Controls: []Control{
		{ID: "CSF:PR.DS-02", Title: "Data-in-transit protection", Description: "The confidentiality, integrity and availability of data-in-transit are protected."},
		{ID: "CSF:PR.PS-01", Title: "Configuration management practices", Description: "Configuration management practices are established and applied."},
		{ID: "CSF:ID.AM-08", Title: "Lifecycle management", Description: "Systems, hardware, software and services are managed throughout their lifecycles."},
	}},
	{ID: "sp80052", Name: "NIST SP 800-52 Rev. 2", Controls: []Control{
		{ID: "SP800-52r2:3.1", Title: "Protocol version support", Description: "Servers should support TLS 1.3 and TLS 1.2, and not TLS 1.1 or earlier."},
		{ID: "SP800-52r2:3.2", Title: "Server keys and certificates", Description: "Certificates use approved key sizes and signature algorithms and are valid for the server name."},
		{ID: "SP800-52r2:3.3", Title: "Cipher suites", Description: "Cipher suites use approved AEAD algorithms and ephemeral key exchange."},
	}},
	{ID: "pcidss4", Name: "PCI DSS v4.0", Controls: []Control{
		{ID: "PCI:4.2.1", Title: "Strong cryptography for transmission", Description: "Strong cryptography protects cardholder data during transmission over open, public networks; certificates are valid and not expired."},
	}},
	{ID: "cis8", Name: "CIS Critical Security Controls v8", Controls: []Control{
		{ID: "CIS:3.10", Title: "Encrypt sensitive data in transit", Description: "Encrypt sensitive data in transit, for example with TLS."},
		{ID: "CIS:4.1", Title: "Secure configuration process", Description: "Establish and maintain a secure configuration process."},
	}},
}

// Mappings from finding rules to controls.
var Mappings = []Mapping{
	{FindingRule: "TLS-HANDSHAKE-FAIL", Controls: []string{"ISO27001:A.8.21", "CSF:PR.DS-02", "CIS:3.10"}},
	{FindingRule: "CERT-INVALID", Controls: []string{"ISO27001:A.8.24", "SP800-52r2:3.2", "PCI:4.2.1", "CSF:PR.DS-02"}},
	{FindingRule: "CERT-EXPIRED", Controls: []string{"ISO27001:A.8.24", "SP800-52r2:3.2", "PCI:4.2.1"}},
	{FindingRule: "CERT-EXPIRING", Controls: []string{"ISO27001:A.8.9", "CSF:ID.AM-08"}},
	{FindingRule: "CERT-WEAK-KEY", Controls: []string{"ISO27001:A.8.24", "SP800-52r2:3.2"}},
	{FindingRule: "CERT-WEAK-SIG", Controls: []string{"ISO27001:A.8.24", "SP800-52r2:3.2"}},
	{FindingRule: "TLS-LEGACY-VERSION", Controls: []string{"ISO27001:A.8.24", "ISO27001:A.8.9", "SP800-52r2:3.1", "PCI:4.2.1", "CIS:4.1"}},
	{FindingRule: "TLS13-MISSING", Controls: []string{"SP800-52r2:3.1", "ISO27001:A.8.24"}},
	{FindingRule: "TLS-WEAK-CIPHER", Controls: []string{"SP800-52r2:3.3", "ISO27001:A.8.24", "PCI:4.2.1"}},
	{FindingRule: "HSTS-MISSING", Controls: []string{"ISO27001:A.8.26", "ISO27001:A.8.20", "CSF:PR.DS-02"}},
	{FindingRule: "HSTS-SHORT", Controls: []string{"ISO27001:A.8.26"}},
	{FindingRule: "HEADER-NOSNIFF-MISSING", Controls: []string{"ISO27001:A.8.26"}},
	{FindingRule: "HEADER-CSP-MISSING", Controls: []string{"ISO27001:A.8.26"}},
	{FindingRule: "OCSP-NOT-STAPLED", Controls: []string{"ISO27001:A.8.9"}},
	{FindingRule: "H2-MISSING", Controls: []string{"CSF:ID.AM-08"}},
	{FindingRule: "H3-ADVERTISED-FAILED", Controls: []string{"ISO27001:A.8.9", "ISO27001:A.8.21"}},
	{FindingRule: "H3-NOT-AVAILABLE", Controls: []string{"CSF:ID.AM-08"}},
	{FindingRule: "PQ-NOT-NEGOTIATED", Controls: []string{"ISO27001:A.8.24", "CSF:ID.AM-08"}},
	{FindingRule: "ECH-NOT-PUBLISHED", Controls: []string{"ISO27001:A.8.20"}},
}

func controlsFor(rule string) []string {
	for _, m := range Mappings {
		if m.FindingRule == rule {
			return m.Controls
		}
	}
	return []string{}
}

func controlByID(id string) (Control, string) {
	for _, f := range Frameworks {
		for _, c := range f.Controls {
			if c.ID == id {
				return c, f.Name
			}
		}
	}
	return Control{ID: id}, ""
}

// ControlStatus is one row of the control mapping for an assessment.
type ControlStatus struct {
	ControlID string   `json:"controlId"`
	Framework string   `json:"framework"`
	Title     string   `json:"title"`
	Status    string   `json:"status"` // supported | gap | partial | not_assessed
	Findings  []string `json:"findings"`
}
