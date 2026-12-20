package sim

import (
	"fmt"
	"net"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NginxServer is one server block that nginx loaded.
type NginxServer struct {
	Listens     []Listen
	Root        string
	Index       []string
	Return      *NginxReturn
	File        string
	Names       []string
	Locations   []*NginxLocation
	ReadTimeout int
	ProxyPass   string
}

// NginxLocation is one location block.
type NginxLocation struct {
	Path        string
	Exact       bool
	ProxyPass   string
	Root        string
	Return      *NginxReturn
	ReadTimeout int
	Autoindex   bool
}

// NginxReturn is a "return CODE TEXT;" directive.
type NginxReturn struct {
	Code int
	Body string
}

// NginxState is the configuration nginx loaded when it last started or reloaded.
type NginxState struct {
	Servers   []*NginxServer
	Upstreams map[string][]string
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
	"upstream": true, "proxy_read_timeout": true, "proxy_connect_timeout": true, "proxy_send_timeout": true, "proxy_set_header": true,
	"proxy_http_version": true, "proxy_buffer_size": true, "proxy_redirect": true, "autoindex": true, "deny": true, "allow": true,
	"gzip": true, "ssl_certificate": true, "ssl_certificate_key": true, "rewrite": true, "expires": true, "client_max_body_size": true,
	"ssl_protocols": true, "types": true, "server_tokens": true, "access_log_off": true,
}

var blockDirectives = map[string]bool{"events": true, "http": true, "server": true, "location": true, "upstream": true}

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
	state := &NginxState{Upstreams: map[string][]string{}}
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
		servers, upstreams, problem := parseConfFile(file, content)
		if problem != "" {
			return nil, problem, path.Base(file)
		}
		state.Servers = append(state.Servers, servers...)
		for name, members := range upstreams {
			state.Upstreams[name] = members
		}
	}

	// A proxy_pass to a name that cannot be resolved stops nginx from starting, as the real one does.
	for _, server := range state.Servers {
		targets := []string{server.ProxyPass}
		for _, location := range server.Locations {
			targets = append(targets, location.ProxyPass)
		}
		for _, target := range targets {
			if target == "" {
				continue
			}
			host, _ := proxyTarget(target)
			if _, isUpstream := state.Upstreams[host]; isUpstream || host == "localhost" || net.ParseIP(host) != nil {
				continue
			}
			if _, resolvable := machine.getentHosts(host); !resolvable {
				return nil, fmt.Sprintf("host not found in upstream \"%s\" in %s", host, server.File), path.Base(server.File)
			}
		}
		for _, members := range state.Upstreams {
			for _, member := range members {
				host, _, _ := strings.Cut(member, ":")
				if host != "localhost" && net.ParseIP(host) == nil {
					if _, resolvable := machine.getentHosts(host); !resolvable {
						return nil, fmt.Sprintf("host not found in upstream \"%s\" in %s", member, server.File), path.Base(server.File)
					}
				}
			}
		}
	}

	return state, "", ""
}

// proxyTarget splits "http://host:port/uri" into the host (or upstream name) and the port (0 when absent).
func proxyTarget(target string) (string, int) {
	target = strings.TrimPrefix(strings.TrimPrefix(target, "http://"), "https://")
	target, _, _ = strings.Cut(target, "/")
	host, port, found := strings.Cut(target, ":")
	if !found {
		return host, 0
	}

	return host, atoi(port)
}

// duration reads 30s, 2m or 90 as seconds.
func nginxSeconds(text string) int {
	switch {
	case strings.HasSuffix(text, "ms"):
		return 0
	case strings.HasSuffix(text, "m"):
		return atoi(strings.TrimSuffix(text, "m")) * 60
	case strings.HasSuffix(text, "h"):
		return atoi(strings.TrimSuffix(text, "h")) * 3600
	}

	return atoi(strings.TrimSuffix(text, "s"))
}

func parseConfFile(file string, content string) ([]*NginxServer, map[string][]string, string) {
	tokens := tokenizeConf(content)
	servers := []*NginxServer{}
	upstreams := map[string][]string{}
	var current *NginxServer
	var location *NginxLocation
	upstreamName := ""
	stack := []string{}

	for index := 0; index < len(tokens); {
		token := tokens[index]
		if token.text == "}" {
			if len(stack) == 0 {
				return nil, nil, fmt.Sprintf("unexpected \"}\" in %s:%d", file, token.line)
			}
			switch stack[len(stack)-1] {
			case "server":
				current = nil
			case "location":
				location = nil
			case "upstream":
				upstreamName = ""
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
			return nil, nil, fmt.Sprintf("unexpected \"%s\" in %s:%d", terminator, file, endLine)
		}

		name := words[0]
		if !knownDirectives[name] {
			return nil, nil, fmt.Sprintf("unknown directive \"%s\" in %s:%d", name, file, token.line)
		}
		inUpstream := len(stack) > 0 && stack[len(stack)-1] == "upstream"
		if terminator == "{" {
			if !blockDirectives[name] {
				return nil, nil, fmt.Sprintf("directive \"%s\" is not terminated by \";\" in %s:%d", name, file, endLine)
			}
			stack = append(stack, name)
			switch name {
			case "server":
				current = &NginxServer{File: file, Index: []string{"index.html"}}
				servers = append(servers, current)
			case "location":
				if current != nil && len(words) >= 2 {
					location = &NginxLocation{Path: words[len(words)-1], Exact: words[1] == "="}
					current.Locations = append(current.Locations, location)
				}
			case "upstream":
				if len(words) >= 2 {
					upstreamName = words[1]
					upstreams[upstreamName] = []string{}
				}
			}
			continue
		}
		if terminator != ";" {
			return nil, nil, fmt.Sprintf("unexpected end of file, expecting \";\" or \"}\" in %s:%d", file, endLine)
		}
		if inUpstream && name == "server" {
			if len(words) >= 2 && upstreamName != "" {
				upstreams[upstreamName] = append(upstreams[upstreamName], words[1])
			}
			continue
		}
		if blockDirectives[name] {
			return nil, nil, fmt.Sprintf("directive \"%s\" has no opening \"{\" in %s:%d", name, file, token.line)
		}

		if current == nil {
			continue
		}
		switch name {
		case "listen":
			if len(words) < 2 {
				return nil, nil, fmt.Sprintf("invalid number of arguments in \"listen\" directive in %s:%d", file, token.line)
			}
			current.Listens = append(current.Listens, parseListen(words[1]))
		case "server_name":
			current.Names = append(current.Names, words[1:]...)
		case "root":
			if len(words) > 1 {
				if location != nil {
					location.Root = words[1]
				} else {
					current.Root = words[1]
				}
			}
		case "index":
			if location == nil {
				current.Index = words[1:]
			}
		case "autoindex":
			if location != nil && len(words) > 1 {
				location.Autoindex = words[1] == "on"
			}
		case "proxy_pass":
			if len(words) > 1 {
				if location != nil {
					location.ProxyPass = words[1]
				} else {
					current.ProxyPass = words[1]
				}
			}
		case "proxy_read_timeout":
			if len(words) > 1 {
				if location != nil {
					location.ReadTimeout = nginxSeconds(words[1])
				} else {
					current.ReadTimeout = nginxSeconds(words[1])
				}
			}
		case "return":
			if len(words) >= 2 {
				code, _ := strconv.Atoi(words[1])
				body := ""
				if len(words) > 2 {
					body = strings.ReplaceAll(words[2], `\n`, "\n")
				}
				if location != nil {
					location.Return = &NginxReturn{Code: code, Body: body}
				} else {
					current.Return = &NginxReturn{Code: code, Body: body}
				}
			}
		}
	}
	if len(stack) > 0 {
		return nil, nil, fmt.Sprintf("unexpected end of file, expecting \"}\" in %s", file)
	}

	return servers, upstreams, ""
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

// nginxServe answers one request for the path "/" (the old entry point).
func (machine *Machine) nginxServe(port int, fromOutside bool, host string) (int, string, bool) {
	response, ok := machine.nginxServePath(port, fromOutside, host, "/")

	return response.Code, response.Body, ok
}

const forbiddenPage = "<html>\n<head><title>403 Forbidden</title></head>\n<body>\n<center><h1>403 Forbidden</h1></center>\n<hr><center>nginx/1.18.0 (Ubuntu)</center>\n</body>\n</html>\n"

func errorPage(code int, text string) string {
	return fmt.Sprintf("<html>\n<head><title>%d %s</title></head>\n<body>\n<center><h1>%d %s</h1></center>\n<hr><center>nginx/1.18.0 (Ubuntu)</center>\n</body>\n</html>\n", code, text, code, text)
}

// pickServer chooses the server block for a port and Host header: a matching name wins, otherwise the first block on the port.
func (state *NginxState) pickServer(port int, fromOutside bool, host string) *NginxServer {
	host = strings.ToLower(strings.Split(host, ":")[0])
	var fallback *NginxServer
	for _, server := range state.Servers {
		for _, listen := range server.Listens {
			if listen.Port != port || (fromOutside && listen.Addr != "0.0.0.0") {
				continue
			}
			for _, name := range server.Names {
				if strings.ToLower(name) == host {
					return server
				}
			}
			if fallback == nil {
				fallback = server
			}
		}
	}

	return fallback
}

// pickLocation finds the location block for a path: an exact match, otherwise the longest prefix.
func (server *NginxServer) pickLocation(requestPath string) *NginxLocation {
	var best *NginxLocation
	for _, location := range server.Locations {
		if location.Exact && location.Path == requestPath {
			return location
		}
		if !location.Exact && strings.HasPrefix(requestPath, location.Path) && (best == nil || len(location.Path) > len(best.Path)) {
			best = location
		}
	}

	return best
}

// nginxServePath answers one request from the loaded config. fromOutside means a client on another machine.
func (machine *Machine) nginxServePath(port int, fromOutside bool, host string, requestPath string) (httpResult, bool) {
	if machine.Nginx == nil {
		return httpResult{}, false
	}
	server := machine.Nginx.pickServer(port, fromOutside, host)
	if server == nil {
		return httpResult{}, false
	}
	location := server.pickLocation(requestPath)
	var rule *NginxReturn
	proxy, root, timeout := server.ProxyPass, server.Root, server.ReadTimeout
	autoindex := false
	if location != nil {
		rule = location.Return
		if location.ProxyPass != "" {
			proxy = location.ProxyPass
		}
		if location.Root != "" {
			root = location.Root
		}
		if location.ReadTimeout > 0 {
			timeout = location.ReadTimeout
		}
		autoindex = location.Autoindex
	} else {
		rule = server.Return
	}
	if rule != nil {
		return httpResult{Code: rule.Code, Body: rule.Body}, true
	}
	if proxy != "" && (location == nil || location.ProxyPass != "" || location.Root == "") {
		return machine.nginxProxy(server, proxy, host, requestPath, firstPositive(timeout, 60)), true
	}

	// A file from disk. The root path keeps its older meaning: no index file is a 404.
	for _, index := range append([]string{}, server.Index...) {
		if requestPath != "/" && !strings.HasSuffix(requestPath, "/") {
			break
		}
		file := path.Join(root, requestPath, index)
		if !machine.FS.Exists(file) {
			continue
		}
		if !machine.access("www-data", file, 4) {
			machine.nginxError(fmt.Sprintf("open() \"%s\" failed (13: Permission denied), client: 127.0.0.1, server: %s, request: \"GET %s HTTP/1.1\", host: \"%s\"", file, firstNonEmpty(strings.Join(server.Names, " "), ""), requestPath, host))

			return httpResult{Code: 403, Body: forbiddenPage}, true
		}
		content, _ := machine.ReadFile(file)

		return httpResult{Code: 200, Body: content}, true
	}
	if requestPath == "/" {
		return httpResult{Code: 404, Body: "<html><head><title>404 Not Found</title></head><body><center><h1>404 Not Found</h1></center></body></html>\n"}, true
	}
	file := path.Join(root, requestPath)
	node := machine.FS.Get(file)
	switch {
	case node == nil:
		machine.nginxError(fmt.Sprintf("open() \"%s\" failed (2: No such file or directory), client: 127.0.0.1, server: %s, request: \"GET %s HTTP/1.1\", host: \"%s\"", file, strings.Join(server.Names, " "), requestPath, host))

		return httpResult{Code: 404, Body: errorPage(404, "Not Found")}, true
	case node.Dir && autoindex:
		return httpResult{Code: 200, Body: "<html><head><title>Index of " + requestPath + "</title></head><body><h1>Index of " + requestPath + "</h1></body></html>\n"}, true
	case node.Dir:
		machine.nginxError(fmt.Sprintf("directory index of \"%s/\" is forbidden, client: 127.0.0.1, server: %s, request: \"GET %s HTTP/1.1\", host: \"%s\"", file, strings.Join(server.Names, " "), requestPath, host))

		return httpResult{Code: 403, Body: forbiddenPage}, true
	case !machine.access("www-data", file, 4):
		machine.nginxError(fmt.Sprintf("open() \"%s\" failed (13: Permission denied), client: 127.0.0.1, server: %s, request: \"GET %s HTTP/1.1\", host: \"%s\"", file, strings.Join(server.Names, " "), requestPath, host))

		return httpResult{Code: 403, Body: forbiddenPage}, true
	}
	content, _ := machine.ReadFile(file)

	return httpResult{Code: 200, Body: content}, true
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}

	return 0
}

func (machine *Machine) nginxError(message string) {
	machine.appendLog("/var/log/nginx/error.log", fmt.Sprintf("%s [error] %d#%d: *1 %s", machine.Now.Format("2006/01/02 15:04:05"), machine.nextPID, machine.nextPID, message))
}

// nginxProxy forwards a request to the upstream and turns failures into 502 and 504, with the lines nginx logs.
func (machine *Machine) nginxProxy(server *NginxServer, target string, host string, requestPath string, readTimeout int) httpResult {
	name, port := proxyTarget(target)
	address := name
	if members, isUpstream := machine.Nginx.Upstreams[name]; isUpstream && len(members) > 0 {
		address, port = func() (string, int) {
			member, number, _ := strings.Cut(members[0], ":")

			return member, atoi(number)
		}()
	}
	if port == 0 {
		port = 80
	}
	ip := address
	if net.ParseIP(address) == nil {
		if address == "localhost" {
			ip = "127.0.0.1"
		} else if resolved, found := machine.getentHosts(address); found {
			ip = resolved
		} else {
			return httpResult{Code: 502, Body: errorPage(502, "Bad Gateway")}
		}
	}
	upstream := fmt.Sprintf("http://%s:%d%s", ip, port, requestPath)
	logLine := func(reason string) {
		machine.nginxError(fmt.Sprintf("%s, client: 127.0.0.1, server: %s, request: \"GET %s HTTP/1.1\", upstream: \"%s\", host: \"%s\"", reason, strings.Join(server.Names, " "), requestPath, upstream, host))
	}
	connection := machine.connect(ip, port, false)
	switch connection.State {
	case "refused":
		logLine("connect() failed (111: Connection refused) while connecting to upstream")

		return httpResult{Code: 502, Body: errorPage(502, "Bad Gateway")}
	case "timeout":
		machine.Advance(60 * time.Second)
		logLine("upstream timed out (110: Connection timed out) while connecting to upstream")

		return httpResult{Code: 504, Body: errorPage(504, "Gateway Time-out")}
	}
	response := machine.deliver(connection, ip, port, firstNonEmpty(host, "localhost"), requestPath, false)
	if response.ConnErr != "" {
		logLine("upstream prematurely closed connection while reading response header from upstream")

		return httpResult{Code: 502, Body: errorPage(502, "Bad Gateway")}
	}
	if response.Delay > readTimeout {
		machine.Advance(time.Duration(readTimeout) * time.Second)
		logLine("upstream timed out (110: Connection timed out) while reading response header from upstream")

		return httpResult{Code: 504, Body: errorPage(504, "Gateway Time-out")}
	}
	machine.Advance(time.Duration(response.Delay) * time.Second)

	return httpResult{Code: response.Code, Body: response.Body}
}

var errorReasonPattern = regexp.MustCompile(`\(\d+: ([^)]+)\)`)
