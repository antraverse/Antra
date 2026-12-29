package remotecfg

// TODO(F6-KEYS): the owner fills these in before release, from `python cfgsign.py keygen` (contract_f6.md
// section 4): cfg1 is the key in use, cfg2 the offline spare. Public halves only (base64, 32 bytes); the private
// files never enter this repository. While both are empty the app accepts no remote config at all (fail closed:
// built-in defaults). The release checklist must refuse a tag while either is empty.
const (
	PublicKeyCfg1 = ""
	PublicKeyCfg2 = ""
)

// keys are the compiled-in config keys by kid.
var keys = map[string]string{"cfg1": PublicKeyCfg1, "cfg2": PublicKeyCfg2}
