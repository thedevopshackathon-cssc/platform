package sim

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// NginxServer is one server block that nginx loaded.
type NginxServer struct {
	Listens []Listen
	Root    string
	Index   []string
	Return  *NginxReturn
	File    string
}

// NginxReturn is a "return CODE TEXT;" directive.
type NginxReturn struct {
	Code int
	Body string
}

// NginxState is the configuration nginx loaded when it last started or reloaded.
type NginxState struct {
	Servers []*NginxServer
}

type confToken struct {
	text string
	line int
}

var knownDirectives = map[string]bool{
	"user": true, "worker_processes": true, "pid": true, "events": true, "worker_connections": true, "http": true, "include": true,
	"sendfile": true, "default_type": true, "server": true, "listen": true, "server_name": true, "root": true, "index": true,
	"return": true, "location": true, "error_log": true, "access_log": true, "try_files": true, "proxy_pass": true,
	"add_header": true, "charset": true, "error_page": true, "keepalive_timeout": true,
}

var blockDirectives = map[string]bool{"events": true, "http": true, "server": true, "location": true}

func tokenizeConf(text string) []confToken {
	tokens := []confToken{}
	line := 1
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch {
		case character == '\n':
			line++
		case character == ' ' || character == '\t' || character == '\r':
		case character == '#':
			for index < len(runes) && runes[index] != '\n' {
				index++
			}
			line++
		case character == '{' || character == '}' || character == ';':
			tokens = append(tokens, confToken{string(character), line})
		case character == '"' || character == '\'':
			quote := character
			word := strings.Builder{}
			for index++; index < len(runes) && runes[index] != quote; index++ {
				if runes[index] == '\n' {
					line++
				}
				word.WriteRune(runes[index])
			}
			tokens = append(tokens, confToken{"\x00" + word.String(), line})
		default:
			word := strings.Builder{}
			for index < len(runes) && !strings.ContainsRune(" \t\r\n{};", runes[index]) {
				word.WriteRune(runes[index])
				index++
			}
			index--
			tokens = append(tokens, confToken{word.String(), line})
		}
	}

	return tokens
}

// parseNginx reads the main config and its includes. The first problem found is returned as nginx would print it.
func (machine *Machine) parseNginx(onlyFile string) (*NginxState, string, string) {
	state := &NginxState{}
	main, found := machine.ReadFile("/etc/nginx/nginx.conf")
	if !found {
		return nil, "open() \"/etc/nginx/nginx.conf\" failed (2: No such file or directory)", "nginx.conf"
	}
	files := []string{"/etc/nginx/nginx.conf"}
	_ = main

	// Included files: conf.d/*.conf and the default site.
	files = append(files, machine.FS.Glob("/etc/nginx/conf.d", "*.conf")...)
	if machine.FS.Exists("/etc/nginx/sites-available/default") {
		files = append(files, "/etc/nginx/sites-available/default")
	}

	for _, file := range files {
		if onlyFile != "" && file != onlyFile {
			continue
		}
		content, _ := machine.ReadFile(file)
		servers, problem := parseConfFile(file, content)
		if problem != "" {
			return nil, problem, path.Base(file)
		}
		state.Servers = append(state.Servers, servers...)
	}

	return state, "", ""
}

func parseConfFile(file string, content string) ([]*NginxServer, string) {
	tokens := tokenizeConf(content)
	servers := []*NginxServer{}
	var current *NginxServer
	stack := []string{}

	for index := 0; index < len(tokens); {
		token := tokens[index]
		if token.text == "}" {
			if len(stack) == 0 {
				return nil, fmt.Sprintf("unexpected \"}\" in %s:%d", file, token.line)
			}
			if stack[len(stack)-1] == "server" {
				current = nil
			}
			stack = stack[:len(stack)-1]
			index++
			continue
		}

		// Collect one directive: words up to ; or {.
		words := []string{}
		terminator := ""
		endLine := token.line
		for index < len(tokens) {
			next := tokens[index]
			if next.text == ";" || next.text == "{" || next.text == "}" {
				terminator = next.text
				endLine = next.line
				index++
				break
			}
			words = append(words, strings.TrimPrefix(next.text, "\x00"))
			index++
		}
		if len(words) == 0 {
			return nil, fmt.Sprintf("unexpected \"%s\" in %s:%d", terminator, file, endLine)
		}

		name := words[0]
		if !knownDirectives[name] {
			return nil, fmt.Sprintf("unknown directive \"%s\" in %s:%d", name, file, token.line)
		}
		if terminator == "{" {
			if !blockDirectives[name] {
				return nil, fmt.Sprintf("directive \"%s\" is not terminated by \";\" in %s:%d", name, file, endLine)
			}
			stack = append(stack, name)
			if name == "server" {
				current = &NginxServer{File: file, Index: []string{"index.html"}}
				servers = append(servers, current)
			}
			continue
		}
		if terminator != ";" {
			return nil, fmt.Sprintf("unexpected end of file, expecting \";\" or \"}\" in %s:%d", file, endLine)
		}
		if blockDirectives[name] {
			return nil, fmt.Sprintf("directive \"%s\" has no opening \"{\" in %s:%d", name, file, token.line)
		}

		if current == nil {
			continue
		}
		switch name {
		case "listen":
			if len(words) < 2 {
				return nil, fmt.Sprintf("invalid number of arguments in \"listen\" directive in %s:%d", file, token.line)
			}
			current.Listens = append(current.Listens, parseListen(words[1]))
		case "root":
			if len(words) > 1 {
				current.Root = words[1]
			}
		case "index":
			current.Index = words[1:]
		case "return":
			if len(words) >= 2 {
				code, _ := strconv.Atoi(words[1])
				body := ""
				if len(words) > 2 {
					body = strings.ReplaceAll(words[2], `\n`, "\n")
				}
				current.Return = &NginxReturn{Code: code, Body: body}
			}
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Sprintf("unexpected end of file, expecting \"}\" in %s", file)
	}

	return servers, ""
}

func parseListen(spec string) Listen {
	if strings.Contains(spec, ":") {
		address, port, _ := strings.Cut(spec, ":")
		number, _ := strconv.Atoi(port)
		if address == "*" || address == "[::]" || address == "" {
			address = "0.0.0.0"
		}

		return Listen{Addr: address, Port: number}
	}
	number, err := strconv.Atoi(spec)
	if err != nil {
		return Listen{Addr: "0.0.0.0", Port: 80}
	}

	return Listen{Addr: "0.0.0.0", Port: number}
}

// nginxTest runs what nginx -t does and returns its output lines and whether it passed.
func (machine *Machine) nginxTest(onlyFile string) (string, bool) {
	_, problem, _ := machine.parseNginx(onlyFile)
	if problem != "" {
		return "nginx: [emerg] " + problem + "\nnginx: configuration file /etc/nginx/nginx.conf test failed\n", false
	}

	return "nginx: the configuration file /etc/nginx/nginx.conf syntax is ok\nnginx: configuration file /etc/nginx/nginx.conf test is successful\n", true
}

// nginxStart loads the config and binds every port. It returns an error message on failure.
func (machine *Machine) nginxStart() string {
	state, problem, _ := machine.parseNginx("")
	if problem != "" {
		return "nginx: [emerg] " + problem
	}

	// nginx must be able to write its log.
	if mount := machine.FS.mountFor("/var/log/nginx/error.log"); mount != nil {
		usedKB, _ := machine.FS.usage(mount)
		if mount.CapKB-usedKB-machine.heldKB(mount) < 4096 {
			return "nginx: [emerg] write() to \"/var/log/nginx/error.log\" failed (28: No space left on device)"
		}
	}

	// Collect the ports to bind and look for conflicts with other programs.
	listens := []Listen{}
	seen := map[string]bool{}
	for _, server := range state.Servers {
		for _, listen := range server.Listens {
			key := fmt.Sprintf("%s:%d", listen.Addr, listen.Port)
			if !seen[key] {
				seen[key] = true
				listens = append(listens, listen)
			}
		}
	}
	for _, listen := range listens {
		if holder := machine.portHolder(listen, "nginx"); holder != nil {
			return fmt.Sprintf("nginx: [emerg] bind() to %s:%d failed (98: Address already in use)", listen.Addr, listen.Port)
		}
	}

	machine.Nginx = state
	machine.spawn(&Proc{Name: "nginx", Cmdline: "nginx: master process /usr/sbin/nginx", User: "root", Unit: "nginx", Listens: listens})
	machine.spawn(&Proc{Name: "nginx", Cmdline: "nginx: worker process", User: "www-data", Unit: "nginx"})

	return ""
}

// nginxListens lists every socket a loaded config binds.
func nginxListens(state *NginxState) []Listen {
	listens := []Listen{}
	seen := map[string]bool{}
	for _, server := range state.Servers {
		for _, listen := range server.Listens {
			key := fmt.Sprintf("%s:%d", listen.Addr, listen.Port)
			if !seen[key] {
				seen[key] = true
				listens = append(listens, listen)
			}
		}
	}

	return listens
}

// portHolder returns a process (not named except) that holds a conflicting socket.
func (machine *Machine) portHolder(wanted Listen, except string) *Proc {
	for _, proc := range machine.Procs {
		if proc.Name == except && except != "" {
			continue
		}
		for _, held := range proc.Listens {
			if held.Port == wanted.Port && (held.Addr == wanted.Addr || held.Addr == "0.0.0.0" || wanted.Addr == "0.0.0.0") {
				return proc
			}
		}
	}

	return nil
}

// nginxServe answers one request from the loaded config. fromOutside means a client on another machine.
func (machine *Machine) nginxServe(port int, fromOutside bool, host string) (int, string, bool) {
	if machine.Nginx == nil {
		return 0, "", false
	}
	for _, server := range machine.Nginx.Servers {
		for _, listen := range server.Listens {
			if listen.Port != port || (fromOutside && listen.Addr != "0.0.0.0") {
				continue
			}
			if server.Return != nil {
				return server.Return.Code, server.Return.Body, true
			}
			for _, index := range server.Index {
				file := path.Join(server.Root, index)
				if !machine.FS.Exists(file) {
					continue
				}
				if !machine.access("www-data", file, 4) {
					machine.appendLog("/var/log/nginx/error.log", fmt.Sprintf("%s [error] %d#%d: *1 open() \"%s\" failed (13: Permission denied), client: 127.0.0.1, server: , request: \"GET / HTTP/1.1\", host: \"%s\"", machine.Now.Format("2006/01/02 15:04:05"), machine.nextPID, machine.nextPID, file, host))
					return 403, "<html>\n<head><title>403 Forbidden</title></head>\n<body>\n<center><h1>403 Forbidden</h1></center>\n<hr><center>nginx/1.18.0 (Ubuntu)</center>\n</body>\n</html>\n", true
				}
				content, _ := machine.ReadFile(file)

				return 200, content, true
			}

			return 404, "<html><head><title>404 Not Found</title></head><body><center><h1>404 Not Found</h1></center></body></html>\n", true
		}
	}

	return 0, "", false
}

var errorReasonPattern = regexp.MustCompile(`\(\d+: ([^)]+)\)`)
