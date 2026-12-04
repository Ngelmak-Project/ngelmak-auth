package logger

import (
	"fmt"

	"auth.ngelmak.org/config"
)

func PrintBanner(cfg *config.AppConfig) {
	fmt.Printf(`
 _   _            _                 _    
| \ | |          | |               | |   
|  \| | __ _  ___| |_ __ ___   __ _| | __
| . \ |/ _`+"`"+` |/ _ \ | '_ `+"`"+` _ \ / _`+"`"+` | |/ /
| |\  | (_| |  __/ | | | | | | (_| |   < 
\_| \_/\__, |\___|_|_| |_| |_|\__,_|_|\_\
        __/ |                            
       |___/                             

%s
Version: %s
Powered by Go + Gin
`, cfg.Name, cfg.Version)
}
