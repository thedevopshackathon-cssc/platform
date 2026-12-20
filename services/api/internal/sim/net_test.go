package sim

import (
	"strings"
	"testing"
)

// curl, nc and openssl tell the stages of a connection apart, as the real tools do.
func TestNetworkToolsTellTheStagesApart(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "net", "net-curl-detective", 5)
	live, _ := sim.find(team.session.ID)
	port := live.values["p_desk"]
	need := func(label string, output string, wanted ...string) {
		t.Helper()
		for _, text := range wanted {
			if !strings.Contains(output, text) {
				t.Fatalf("%s: want %q in:\n%s", label, text, output)
			}
		}
	}

	need("refused", team.run("curl -v http://desk.gcpd.test:"+port), "Trying 127.0.0.1:"+port, "Connection refused", "curl: (7)")
	need("nc refused", team.run("nc -zv desk.gcpd.test "+port), "Connection refused")
	team.run("sudo systemctl start desk-site")
	need("success", team.run("curl -v http://desk.gcpd.test:"+port), "Connected to desk.gcpd.test", "> GET / HTTP/1.1", "< HTTP/1.1 200 OK", live.values["desk_word"])
	need("status code only", team.run("curl -s -o /dev/null -w '%{http_code}' http://desk.gcpd.test:"+port), "200")
	need("head", team.run("curl -I http://desk.gcpd.test:"+port), "HTTP/1.1 200 OK")
	need("nc open", team.run("nc -zv desk.gcpd.test "+port), "succeeded")
	need("no such name", team.run("curl http://nobody.gcpd.test"), "curl: (6) Could not resolve host")
	need("a timeout with a limit", team.run("curl --max-time 5 http://reports.gcpd.test"), "curl: (28) Connection timed out after 5001 milliseconds")
	need("an expired certificate", team.run("curl https://portal.gcpd.test"), "curl: (60) SSL certificate problem: certificate has expired")
	need("ignoring it", team.run("curl -k https://portal.gcpd.test"), live.values["portal_word"])
	need("plain http on the tls port", team.run("curl http://portal.gcpd.test:443"), "The plain HTTP request was sent to HTTPS port")
	need("the certificate dates", team.run("echo | openssl s_client -connect portal.gcpd.test:443 2>/dev/null | openssl x509 -noout -dates"), "notBefore=", "notAfter=")
	need("verify result", team.run("openssl s_client -connect portal.gcpd.test:443"), "certificate has expired")
	need("a 404", team.run("curl -i http://news.gcpd.test/missing"), "HTTP/1.1 404")
	need("fail on error", team.run("curl -sf http://news.gcpd.test/missing; echo exit=$?"), "exit=22")
}

// nginx reports the three proxy failures the way the real server does, in its status and in its log.
func TestNginxProxyFailuresAreLogged(t *testing.T) {
	sim := newSim(t)
	team := newPlayer(t, sim, "net", "net-the-proxy-gives-502-then-504", 2)
	live, _ := sim.find(team.session.ID)
	if output := team.run("curl -s -o /dev/null -w '%{http_code}' http://localhost/"); !strings.Contains(output, "502") {
		t.Fatalf("a refused upstream is a 502, got %q", output)
	}
	if log := team.run("sudo cat /var/log/nginx/error.log"); !strings.Contains(log, "connect() failed (111: Connection refused) while connecting to upstream") {
		t.Fatalf("the log must say why, got %q", log)
	}
	// A config that names a host nobody can resolve stops nginx from loading.
	team.run("sudo sed -i 's#http://127.0.0.1:" + live.values["status_port"] + "#http://nobody-here#' /etc/nginx/conf.d/gazette.conf")
	if output := team.run("sudo nginx -t"); !strings.Contains(output, "host not found in upstream \"nobody-here\"") {
		t.Fatalf("an unknown upstream host must fail the config test, got %q", output)
	}
}
