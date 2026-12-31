package mcmp

type DatabaseServer struct {
	FQDN string `json:"fqdn"`
	SID  string `json:"sid,omitempty"`
	PDB  string `json:"pdb,omitempty"`
}
