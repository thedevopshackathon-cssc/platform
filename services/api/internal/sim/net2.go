package sim

import (
	"encoding/base64"
	"fmt"
	"net"
	"path"
	"strconv"
	"strings"
	"time"
)

// The network of the lab: other machines that can be reached by name or address, with open, closed and filtered ports, web pages that
// are slow or missing, and certificates. curl, openssl and nc talk to it, and so does nginx when it proxies to another machine.

// Route is one answer a web server gives for a path.
type Route struct {
	Status int
	Body   string
	Delay  int
}

// RemoteTLS is the certificate of a port.
type RemoteTLS struct {
	Names    []string
	NotAfter time.Time
	Issuer   string
}

// RemotePort is one port of a remote machine. State is open, closed (connection refused) or filtered (no answer).
type RemotePort struct {
	State  string
	TLS    *RemoteTLS
	Routes map[string]Route
	Banner string
}

// RemoteHost is another machine.
type RemoteHost struct {
	IP    string
	Ports map[int]*RemotePort
}

// connection is the outcome of trying to reach a port.
type connection struct {
	State  string // ok, refused or timeout
	Remote *RemotePort
}

func isLocalAddress(machine *Machine, ip string) bool {
	return strings.HasPrefix(ip, "127.") || ip == "::1" || ip == "0.0.0.0" || ip == machine.IP
}

// connect tries a TCP connection to an address and port.
func (machine *Machine) connect(ip string, port int, fromOutside bool) connection {
	if isLocalAddress(machine, ip) {
		if fromOutside && !machine.firewallAllowsExternal(port) {
			return connection{State: "timeout"}
		}
		for _, proc := range machine.Procs {
			for _, listen := range proc.Listens {
				if listen.Port != port {
					continue
				}
				if listen.Addr == "0.0.0.0" || strings.HasPrefix(ip, "127.") && listen.Addr == "127.0.0.1" {
					return connection{State: "ok"}
				}
			}
		}
		if machine.K8s != nil {
			for _, service := range machine.K8s.Services {
				for _, servicePort := range service.Ports {
					if servicePort.NodePort == port && service.Type == "NodePort" {
						return connection{State: "ok"}
					}
				}
			}
		}

		return connection{State: "refused"}
	}
	host := machine.World[ip]
	if host == nil {
		return connection{State: "timeout"}
	}
	remote := host.Ports[port]
	switch {
	case remote == nil || remote.State == "closed":
		return connection{State: "refused"}
	case remote.State == "filtered":
		return connection{State: "timeout"}
	}

	return connection{State: "ok", Remote: remote}
}

// deliver sends a plain HTTP request over an open connection.
func (machine *Machine) deliver(conn connection, ip string, port int, host string, requestPath string, fromOutside bool) httpResult {
	if conn.Remote == nil {
		return machine.httpRequest(host, port, requestPath, fromOutside)
	}
	if conn.Remote.TLS != nil {
		return httpResult{ConnErr: "Connection reset by peer"}
	}

	return remoteAnswer(conn.Remote, requestPath)
}

func remoteAnswer(remote *RemotePort, requestPath string) httpResult {
	if route, found := remote.Routes[requestPath]; found {
		return httpResult{Code: firstPositive(route.Status, 200), Body: route.Body, Delay: route.Delay}
	}
	if requestPath == "/" || requestPath == "" {
		return httpResult{Code: 200, Body: firstNonEmpty(remote.Banner, "<html><body>It works</body></html>") + "\n"}
	}

	return httpResult{Code: 404, Body: "<html><head><title>404 Not Found</title></head><body><h1>Not Found</h1><p>The requested URL " + requestPath + " was not found on this server.</p></body></html>\n"}
}

// httpRequest answers a request to a port of this machine, for a path and a Host header.
func (machine *Machine) httpRequest(host string, port int, requestPath string, fromOutside bool) httpResult {
	if fromOutside && !machine.firewallAllowsExternal(port) {
		return httpResult{ConnErr: "Connection timed out"}
	}
	for _, proc := range machine.Procs {
		for _, listen := range proc.Listens {
			if listen.Port != port || (fromOutside && listen.Addr != "0.0.0.0") {
				continue
			}
			if proc.Name == "docker-proxy" && machine.Docker != nil {
				if served, ok := machine.Docker.serve(port); ok {
					return served
				}

				continue
			}
			if proc.Name == "nginx" {
				if response, ok := machine.nginxServePath(port, fromOutside, host, requestPath); ok {
					return response
				}

				continue
			}
			if proc.Routes != nil {
				if route, found := proc.Routes[requestPath]; found {
					return httpResult{Code: firstPositive(route.Status, 200), Body: route.Body, Delay: route.Delay}
				}
				if requestPath == "/" && proc.Banner != "" {
					return httpResult{Code: 200, Body: proc.Banner + "\n"}
				}

				return httpResult{Code: 404, Body: "Not Found\n"}
			}
			if proc.ServeDir != "" {
				file := proc.ServeDir + "/index.html"
				if requestPath != "/" {
					file = proc.ServeDir + requestPath
				}
				if content, found := machine.ReadFile(file); found {
					return httpResult{Code: 200, Body: content}
				}

				return httpResult{Code: 404, Body: "Error response\nError code: 404\n"}
			}

			return httpResult{Code: 200, Body: firstNonEmpty(proc.Banner, "")}
		}
	}
	if machine.K8s != nil {
		if served, ok := machine.K8s.serveNodePort(port); ok {
			return served
		}
	}

	return httpResult{ConnErr: "Connection refused"}
}

// resolveName turns a host name into an address the way a program on this machine would.
func (machine *Machine) resolveName(name string) (string, bool) {
	if net.ParseIP(name) != nil {
		return name, true
	}
	if name == "localhost" {
		return "127.0.0.1", true
	}
	if name == machine.Hostname {
		return machine.IP, true
	}

	return machine.getentHosts(name)
}

// ---- curl -------------------------------------------------------------------------------------------------------

type curlRequest struct {
	scheme, host, path string
	port               int
}

func parseCurlURL(text string) (curlRequest, bool) {
	request := curlRequest{scheme: "http", path: "/"}
	if scheme, rest, found := strings.Cut(text, "://"); found {
		request.scheme, text = strings.ToLower(scheme), rest
	}
	hostPart, requestPath, hasPath := strings.Cut(text, "/")
	if hasPath {
		request.path = "/" + requestPath
	}
	host, port, hasPort := strings.Cut(hostPart, ":")
	request.host = host
	if hasPort {
		request.port = atoi(port)
	} else if request.scheme == "https" {
		request.port = 443
	} else {
		request.port = 80
	}

	return request, request.host != "" && (request.scheme == "http" || request.scheme == "https")
}

func cmdCurl(c *cmd) result {
	machine := c.machine()
	flags := map[string]bool{}
	values := map[string]string{}
	url := ""
	valueLetters := map[rune]string{'o': "o", 'w': "w", 'm': "m", 'H': "H", 'X': "X", 'd': "d", 'u': "u", 'A': "A"}
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "--max-time" || arg == "--connect-timeout" || arg == "--resolve" || arg == "--output" || arg == "--write-out" || arg == "--header" || arg == "--request" || arg == "--data" || arg == "--retry":
			if index+1 < len(c.args) {
				index++
				values[strings.TrimPrefix(arg, "--")] = c.args[index]
			}
		case strings.HasPrefix(arg, "--"):
			flags[strings.TrimPrefix(arg, "--")] = true
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			for position, letter := range arg[1:] {
				if key, takesValue := valueLetters[letter]; takesValue {
					rest := arg[position+2:]
					if rest == "" && index+1 < len(c.args) {
						index++
						rest = c.args[index]
					}
					values[key] = rest
					break
				}
				switch letter {
				case 's', 'S', 'v', 'k', 'I', 'L', 'f', 'i':
					flags[string(letter)] = true
				default:
					return result{out: fmt.Sprintf("curl: option -%c: is unknown\ncurl: try 'curl --help' for more information\n", letter), status: 2}
				}
			}
		default:
			url = arg
		}
	}
	if url == "" {
		return result{out: "curl: try 'curl --help' or 'curl --manual' for more information\n", status: 2}
	}
	request, valid := parseCurlURL(url)
	if !valid {
		return result{out: fmt.Sprintf("curl: (3) URL using bad/illegal format or missing URL\n"), status: 3}
	}
	maxTime := atoi(firstNonEmpty(values["m"], values["max-time"]))
	connectTimeout := atoi(values["connect-timeout"])
	silent := flags["s"] && !flags["S"]
	verbose := flags["v"]
	out := strings.Builder{}
	note := func(line string) {
		if verbose {
			out.WriteString("* " + line + "\n")
		}
	}
	fail := func(code int, text string) result {
		if !silent {
			out.WriteString(fmt.Sprintf("curl: (%d) %s\n", code, text))
		}

		return result{out: out.String(), status: code}
	}

	// Name resolution, with --resolve as an override.
	ip, found := "", false
	if override := values["resolve"]; override != "" {
		parts := strings.Split(override, ":")
		if len(parts) == 3 && parts[0] == request.host && atoi(parts[1]) == request.port {
			ip, found = parts[2], true
		}
	}
	if !found {
		ip, found = machine.resolveName(request.host)
	}
	if !found {
		note(fmt.Sprintf("Could not resolve host: %s", request.host))
		note("Closing connection")

		return fail(6, "Could not resolve host: "+request.host)
	}
	note(fmt.Sprintf("Host %s:%d was resolved.", request.host, request.port))
	note("IPv6: (none)")
	note("IPv4: " + ip)
	note(fmt.Sprintf("  Trying %s:%d...", ip, request.port))

	conn := machine.connect(ip, request.port, false)
	switch conn.State {
	case "refused":
		note(fmt.Sprintf("connect to %s port %d from 127.0.0.1 port 40418 failed: Connection refused", ip, request.port))
		note(fmt.Sprintf("Failed to connect to %s port %d after 0 ms: Couldn't connect to server", request.host, request.port))
		note("Closing connection")

		return fail(7, fmt.Sprintf("Failed to connect to %s port %d after 0 ms: Couldn't connect to server", request.host, request.port))
	case "timeout":
		wait := firstPositive(connectTimeout, maxTime, 130)
		machine.Advance(time.Duration(wait) * time.Second)
		if connectTimeout > 0 || maxTime > 0 {
			note(fmt.Sprintf("Connection timed out after %d milliseconds", wait*1000+1))
			note("Closing connection")

			return fail(28, fmt.Sprintf("Connection timed out after %d milliseconds", wait*1000+1))
		}
		note(fmt.Sprintf("connect to %s port %d from 127.0.0.1 port 40418 failed: Connection timed out", ip, request.port))
		note(fmt.Sprintf("Failed to connect to %s port %d after 130001 ms: Connection timed out", request.host, request.port))
		note("Closing connection")

		return fail(28, fmt.Sprintf("Failed to connect to %s port %d after 130001 ms: Connection timed out", request.host, request.port))
	}
	note(fmt.Sprintf("Connected to %s (%s) port %d", request.host, ip, request.port))

	// TLS.
	if request.scheme == "https" {
		if conn.Remote == nil || conn.Remote.TLS == nil {
			note("TLS handshake failed")

			return fail(35, "error:0A00010B:SSL routines::wrong version number")
		}
		tls := conn.Remote.TLS
		note("SSL connection using TLSv1.3 / TLS_AES_256_GCM_SHA384")
		if !flags["k"] && !flags["insecure"] {
			if machine.Now.After(tls.NotAfter) {
				note("SSL certificate verify result: certificate has expired (10), continuing anyway.")
				text := "SSL certificate problem: certificate has expired\nMore details here: https://curl.se/docs/sslcerts.html\n\ncurl failed to verify the legitimacy of the server and therefore could not\nestablish a secure connection to it. To learn more about this situation and\nhow to fix it, please visit the web page mentioned above."
				note("Closing connection")

				return fail(60, text)
			}
			matched := false
			for _, name := range tls.Names {
				if strings.EqualFold(name, request.host) || strings.HasPrefix(name, "*.") && strings.HasSuffix(request.host, name[1:]) {
					matched = true
				}
			}
			if !matched {
				note("Closing connection")

				return fail(60, fmt.Sprintf("SSL: no alternative certificate subject name matches target host name '%s'\nMore details here: https://curl.se/docs/sslcerts.html", request.host))
			}
		}
	}

	hostHeader := request.host
	if request.port != 80 && request.port != 443 {
		hostHeader = fmt.Sprintf("%s:%d", request.host, request.port)
	}
	method := firstNonEmpty(values["X"], values["request"], map[bool]string{true: "HEAD", false: "GET"}[flags["I"]])
	if verbose {
		out.WriteString(fmt.Sprintf("> %s %s HTTP/1.1\n> Host: %s\n> User-Agent: curl/8.5.0\n> Accept: */*\n>\n", method, request.path, hostHeader))
	}
	var response httpResult
	if conn.Remote != nil && conn.Remote.TLS != nil && request.scheme == "http" {
		response = httpResult{Code: 400, Body: "<html>\n<head><title>400 The plain HTTP request was sent to HTTPS port</title></head>\n<body>\n<center><h1>400 Bad Request</h1></center>\n<center>The plain HTTP request was sent to HTTPS port</center>\n</body>\n</html>\n"}
	} else if conn.Remote != nil {
		response = remoteAnswer(conn.Remote, request.path)
	} else {
		response = machine.httpRequest(request.host, request.port, request.path, false)
	}
	if response.ConnErr != "" {
		return fail(52, "Empty reply from server")
	}
	if maxTime > 0 && response.Delay > maxTime {
		machine.Advance(time.Duration(maxTime) * time.Second)

		return fail(28, fmt.Sprintf("Operation timed out after %d milliseconds with 0 bytes received", maxTime*1000+1))
	}
	machine.Advance(time.Duration(response.Delay) * time.Second)
	headers := fmt.Sprintf("HTTP/1.1 %d %s\nServer: nginx/1.18.0 (Ubuntu)\nContent-Type: text/html\nContent-Length: %d\n", response.Code, statusText[response.Code], len(response.Body))
	if verbose {
		for _, line := range strings.Split(strings.TrimRight(headers, "\n"), "\n") {
			out.WriteString("< " + line + "\n")
		}
		out.WriteString("<\n")
	}
	switch {
	case flags["I"]:
		out.WriteString(headers + "\n")
	case flags["i"]:
		out.WriteString(headers + "\n" + response.Body)
	default:
		if target := firstNonEmpty(values["o"], values["output"]); target != "" && target != "-" {
			if target != "/dev/null" {
				_ = machine.WriteFile(c.abs(target), response.Body, c.eff)
			}
		} else {
			out.WriteString(response.Body)
		}
	}
	note(fmt.Sprintf("Connection #0 to host %s left intact", request.host))
	if format := firstNonEmpty(values["w"], values["write-out"]); format != "" {
		replacer := strings.NewReplacer("%{http_code}", strconv.Itoa(response.Code), "%{remote_ip}", ip, "%{time_total}", "0.012", "%{exitcode}", "0", "\\n", "\n")
		out.WriteString(replacer.Replace(format))
	}
	if (flags["f"] || flags["fail"]) && response.Code >= 400 {
		out.Reset()
		if !silent {
			out.WriteString(fmt.Sprintf("curl: (22) The requested URL returned error: %d\n", response.Code))
		}

		return result{out: out.String(), status: 22}
	}

	return result{out: out.String()}
}

// ---- openssl and nc ---------------------------------------------------------------------------------------------

func certificateText(host string, tls *RemoteTLS, now time.Time) string {
	notBefore := tls.NotAfter.Add(-90 * 24 * time.Hour)
	body := fmt.Sprintf("CN=%s;notBefore=%s;notAfter=%s", host, notBefore.Format("Jan _2 15:04:05 2006 GMT"), tls.NotAfter.Format("Jan _2 15:04:05 2006 GMT"))

	return "-----BEGIN CERTIFICATE-----\n" + base64.StdEncoding.EncodeToString([]byte(body)) + "\n-----END CERTIFICATE-----\n"
}

func cmdOpenssl(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 {
		return result{out: "OpenSSL 3.0.13 30 Jan 2024 (Library: OpenSSL 3.0.13 30 Jan 2024)\n"}
	}
	switch c.args[0] {
	case "version":
		return result{out: "OpenSSL 3.0.13 30 Jan 2024 (Library: OpenSSL 3.0.13 30 Jan 2024)\n"}
	case "s_client":
		target, server := "", ""
		for index := 1; index < len(c.args); index++ {
			switch c.args[index] {
			case "-connect":
				if index+1 < len(c.args) {
					index++
					target = c.args[index]
				}
			case "-servername":
				if index+1 < len(c.args) {
					index++
					server = c.args[index]
				}
			}
		}
		host, portText, _ := strings.Cut(target, ":")
		port := firstPositive(atoi(portText), 443)
		if host == "" {
			return result{out: "s_client: Use -help for summary.\n", status: 1}
		}
		ip, found := machine.resolveName(host)
		if !found {
			return result{out: fmt.Sprintf("s_client: Cannot resolve host %s: Name or service not known\n", host), status: 1}
		}
		conn := machine.connect(ip, port, false)
		if conn.State == "refused" {
			return result{out: fmt.Sprintf("%s:%d: Connection refused\nconnect:errno=111\n", ip, port), status: 1}
		}
		if conn.State == "timeout" {
			machine.Advance(30 * time.Second)

			return result{out: fmt.Sprintf("connect:errno=110\n"), status: 1}
		}
		if conn.Remote == nil || conn.Remote.TLS == nil {
			return result{out: "CONNECTED(00000003)\n00A0:error:0A00010B:SSL routines:ssl3_get_record:wrong version number\n---\nno peer certificate available\n---\n", status: 1}
		}
		tls := conn.Remote.TLS
		name := firstNonEmpty(server, host)
		out := strings.Builder{}
		out.WriteString("CONNECTED(00000003)\n")
		verifyCode, verifyText := 0, "ok"
		if machine.Now.After(tls.NotAfter) {
			verifyCode, verifyText = 10, "certificate has expired"
			out.WriteString("depth=0 CN = " + name + "\nverify error:num=10:certificate has expired\n")
		}
		out.WriteString(fmt.Sprintf("---\nCertificate chain\n 0 s:CN = %s\n   i:CN = %s\n---\nServer certificate\n", name, firstNonEmpty(tls.Issuer, "Gotham Test CA")))
		out.WriteString(certificateText(name, tls, machine.Now))
		out.WriteString(fmt.Sprintf("subject=CN = %s\nissuer=CN = %s\n---\nSSL handshake has read 1403 bytes and written 392 bytes\nVerification: %s\n", name, firstNonEmpty(tls.Issuer, "Gotham Test CA"), map[bool]string{true: "OK", false: "FAILED"}[verifyCode == 0]))
		out.WriteString(fmt.Sprintf("Verify return code: %d (%s)\n", verifyCode, verifyText))

		return result{out: out.String()}
	case "x509":
		decoded := ""
		inside := false
		for _, line := range strings.Split(c.stdin, "\n") {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "-----BEGIN CERTIFICATE"):
				inside = true
			case strings.HasPrefix(line, "-----END CERTIFICATE"):
				inside = false
			case inside:
				if raw, err := base64.StdEncoding.DecodeString(line); err == nil && strings.Contains(string(raw), "notAfter=") {
					decoded = string(raw)
				}
			}
		}
		if decoded == "" {
			return result{out: "Could not read certificate from <stdin>\nUnable to load certificate\n", status: 1}
		}
		fields := map[string]string{}
		for _, part := range strings.Split(decoded, ";") {
			key, value, _ := strings.Cut(part, "=")
			fields[key] = value
		}
		out := strings.Builder{}
		for _, arg := range c.args[1:] {
			switch arg {
			case "-dates":
				out.WriteString("notBefore=" + fields["notBefore"] + "\nnotAfter=" + fields["notAfter"] + "\n")
			case "-enddate":
				out.WriteString("notAfter=" + fields["notAfter"] + "\n")
			case "-startdate":
				out.WriteString("notBefore=" + fields["notBefore"] + "\n")
			case "-subject":
				out.WriteString("subject=CN = " + fields["CN"] + "\n")
			}
		}

		return result{out: out.String()}
	}

	return result{out: fmt.Sprintf("Invalid command '%s'; type \"help\" for a list.\n", c.args[0]), status: 1}
}

func cmdNc(c *cmd) result {
	machine := c.machine()
	verbose := false
	words := []string{}
	for index := 0; index < len(c.args); index++ {
		arg := c.args[index]
		switch {
		case arg == "-w" || arg == "-W":
			index++
		case strings.HasPrefix(arg, "-"):
			verbose = verbose || strings.Contains(arg, "v")
		default:
			words = append(words, arg)
		}
	}
	if len(words) < 2 {
		return result{out: "usage: nc [-46bCDdFhklNnrStUuvZz] [-I length] [-i interval] [-M ttl]\n", status: 1}
	}
	host, port := words[0], atoi(words[1])
	ip, found := machine.resolveName(host)
	if !found {
		return result{out: fmt.Sprintf("nc: getaddrinfo for host \"%s\" port %d: Name or service not known\n", host, port), status: 1}
	}
	conn := machine.connect(ip, port, false)
	switch conn.State {
	case "refused":
		return result{out: fmt.Sprintf("nc: connect to %s port %d (tcp) failed: Connection refused\n", host, port), status: 1}
	case "timeout":
		machine.Advance(10 * time.Second)

		return result{out: fmt.Sprintf("nc: connect to %s port %d (tcp) failed: Connection timed out\n", host, port), status: 1}
	}
	if verbose {
		return result{out: fmt.Sprintf("Connection to %s %d port [tcp/*] succeeded!\n", host, port)}
	}

	return result{}
}

var _ = path.Base

func registerNet() {
	builtins["curl"] = cmdCurl
	builtins["openssl"] = cmdOpenssl
	builtins["nc"] = cmdNc
	builtins["netcat"] = cmdNc
	for _, name := range []string{"nc", "netcat", "openssl"} {
		delete(notInstalled, name)
	}
}
