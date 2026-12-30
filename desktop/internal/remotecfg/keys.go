package remotecfg

// Config keys (contract_f6.md section 4), made with `python cfgsign.py keygen`: cfg1 is the key in use,
// cfg2 the offline spare. Public halves only (base64, 32 bytes); the private files never enter this
// repository. An empty key accepts nothing (fail closed: built-in defaults).
const (
	PublicKeyCfg1 = "ymYN8u+5atCtWwWM8CvX9Mi/Zwn5Gv1oX23yj2V7IFc="
	PublicKeyCfg2 = "L9b4N1LuXaGFWYJelz+A4LoaQ4ByDwg2RO7sJh+6Hig="
)

// keys are the compiled-in config keys by kid.
var keys = map[string]string{"cfg1": PublicKeyCfg1, "cfg2": PublicKeyCfg2}
