package core

var ModuleIDs = []string{"system", "energy", "github", "tools", "environment", "startup", "projects", "ports", "docker", "clash"}

func DefaultModules() []string { return append([]string(nil), ModuleIDs[:len(ModuleIDs)-1]...) }
func ValidModule(id string) bool {
	for _, item := range ModuleIDs {
		if item == id {
			return true
		}
	}
	return false
}
