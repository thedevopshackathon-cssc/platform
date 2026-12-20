package sim

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func registerKubectl() {
	builtins["kubectl"] = cmdKubectl
	delete(notInstalled, "kubectl")
}

// kubeArgs are the flags and words of one kubectl command.
type kubeArgs struct {
	words     []string
	namespace string
	allNS     bool
	output    string
	selector  string
	files     []string
	flags     map[string]string
	bools     map[string]bool
}

var kubeValueFlags = map[string]string{
	"-n": "namespace", "--namespace": "namespace", "-o": "output", "--output": "output", "-l": "selector", "--selector": "selector",
	"-f": "file", "--filename": "file", "--replicas": "replicas", "--tail": "tail", "--to-revision": "to-revision", "--image": "image",
	"--from-literal": "from-literal", "--limits": "limits", "--requests": "requests", "--from": "from", "-c": "container", "--container": "container",
	"--timeout": "timeout", "--patch": "patch", "--restart": "restart", "--env": "env", "--port": "port", "-e": "env", "--type": "type", "--sort-by": "sort-by", "--field-selector": "field-selector",
}

var kubeBoolFlags = map[string]string{
	"-A": "all", "--all-namespaces": "all", "--show-labels": "labels", "--previous": "previous", "-i": "i", "-t": "t", "-it": "it", "--rm": "rm", "-w": "watch", "--watch": "watch",
	"--all": "everything", "--current": "current", "--no-headers": "noheaders", "--ignore-not-found": "ignore",
}

func parseKube(args []string, patchMode bool) (*kubeArgs, string) {
	parsed := &kubeArgs{flags: map[string]string{}, bools: map[string]bool{}}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			parsed.words = append(parsed.words, args[index:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			parsed.words = append(parsed.words, arg)
			continue
		}
		name, inline, hasInline := strings.Cut(arg, "=")
		if name == "-p" {
			if patchMode {
				name = "--patch"
			} else {
				parsed.bools["previous"] = true
				continue
			}
		}
		if canonical, found := kubeValueFlags[name]; found {
			value := inline
			if !hasInline {
				if index+1 >= len(args) {
					return parsed, fmt.Sprintf("error: flag needs an argument: %s", name)
				}
				index++
				value = args[index]
			}
			switch canonical {
			case "namespace":
				parsed.namespace = value
			case "output":
				parsed.output = value
			case "selector":
				parsed.selector = value
			case "file":
				parsed.files = append(parsed.files, value)
			default:
				if previous, set := parsed.flags[canonical]; set && (canonical == "env" || canonical == "from-literal") {
					value = previous + "\n" + value
				}
				parsed.flags[canonical] = value
			}
			continue
		}
		if canonical, found := kubeBoolFlags[name]; found {
			parsed.bools[canonical] = true
			if canonical == "all" {
				parsed.allNS = true
			}
			continue
		}
		if strings.HasPrefix(name, "--") {
			parsed.flags[strings.TrimPrefix(name, "--")] = inline
			continue
		}

		return parsed, fmt.Sprintf("error: unknown shorthand flag: '%s' in %s", strings.TrimPrefix(name, "-"), name)
	}

	return parsed, ""
}

func (parsed *kubeArgs) ns(k *K8sState) string {
	return firstNonEmpty(parsed.namespace, k.CurrentNS)
}

// resource kinds and their short names.
var kindNames = map[string]string{
	"pod": "pod", "pods": "pod", "po": "pod", "deployment": "deployment", "deployments": "deployment", "deploy": "deployment",
	"service": "service", "services": "service", "svc": "service", "configmap": "configmap", "configmaps": "configmap", "cm": "configmap",
	"namespace": "namespace", "namespaces": "namespace", "ns": "namespace", "endpoints": "endpoints", "endpoint": "endpoints", "ep": "endpoints",
	"event": "event", "events": "event", "ev": "event", "node": "node", "nodes": "node", "all": "all", "replicaset": "replicaset", "rs": "replicaset", "replicasets": "replicaset",
}

func cmdKubectl(c *cmd) result {
	machine := c.machine()
	if len(c.args) == 0 || c.args[0] == "--help" || c.args[0] == "help" {
		return result{out: "kubectl controls the Kubernetes cluster manager.\n\n Basic Commands:\n  get           Display one or many resources\n  describe      Show details of a specific resource or group of resources\n  logs          Print the logs for a container in a pod\n  apply         Apply a configuration to a resource by file name\n  delete        Delete resources\n  exec          Execute a command in a container\n\n Deploy Commands:\n  rollout       Manage the rollout of a resource\n  scale         Set a new size for a deployment\n  set           Set specific features on objects\n\nUsage:\n  kubectl [flags] [options]\n"}
	}
	if machine.K8s == nil {
		return result{out: "The connection to the server localhost:8080 was refused - did you specify the right host or port?\n", status: 1}
	}
	k := machine.K8s
	sub, rest := c.args[0], c.args[1:]
	parsed, problem := parseKube(rest, sub == "patch")
	if problem != "" {
		return result{out: problem + "\n", status: 1}
	}

	switch sub {
	case "version":
		return result{out: "Client Version: v1.29.2\nKustomize Version: v5.0.4-0.20230601165947-6ce0bf390ce3\nServer Version: v1.29.2\n"}
	case "cluster-info":
		return result{out: "Kubernetes control plane is running at https://127.0.0.1:6443\nCoreDNS is running at https://127.0.0.1:6443/api/v1/namespaces/kube-system/services/kube-dns:dns/proxy\n"}
	case "config":
		return k.cmdConfig(parsed)
	case "get":
		return k.cmdGet(parsed)
	case "describe":
		return k.cmdDescribe(parsed)
	case "logs":
		return k.cmdLogs(parsed)
	case "apply", "create":
		return k.cmdApply(c, sub, parsed)
	case "delete":
		return k.cmdDelete(c, parsed)
	case "set":
		return k.cmdSet(parsed)
	case "scale":
		return k.cmdScale(parsed)
	case "rollout":
		return k.cmdRollout(parsed)
	case "exec":
		return k.cmdExec(parsed, rest)
	case "patch":
		return k.cmdPatch(parsed)
	case "run":
		return k.cmdRun(parsed)
	case "edit":
		return result{out: "error: kubectl edit is not available in this lab terminal. Change the manifest file and run kubectl apply -f, or use kubectl set, scale or patch.\n", status: 1}
	}

	return result{out: fmt.Sprintf("error: unknown command \"%s\" for \"kubectl\"\n%s\nRun 'kubectl --help' for usage.\n", sub, didYouMean(sub, []string{"get", "describe", "logs", "apply", "create", "delete", "set", "scale", "rollout", "exec", "patch", "run", "config", "edit", "label", "annotate", "expose", "version"})), status: 1}
}

func (k *K8sState) cmdConfig(parsed *kubeArgs) result {
	if len(parsed.words) == 0 {
		return result{out: "Modify kubeconfig files using subcommands like \"kubectl config set current-context my-context\".\n"}
	}
	switch parsed.words[0] {
	case "current-context":
		return result{out: k.Context + "\n"}
	case "get-contexts":
		return result{out: table([][]string{{"CURRENT", "NAME", "CLUSTER", "AUTHINFO", "NAMESPACE"}, {"*", k.Context, k.Context, k.Context, k.CurrentNS}})}
	case "set-context":
		if namespace := parsed.flags["namespace"]; namespace != "" {
			k.CurrentNS = namespace
		}
		if value := parsed.namespace; value != "" {
			k.CurrentNS = value
		}

		return result{out: fmt.Sprintf("Context \"%s\" modified.\n", k.Context)}
	case "view":
		return result{out: fmt.Sprintf("apiVersion: v1\nclusters:\n- cluster:\n    server: https://127.0.0.1:6443\n  name: %s\ncontexts:\n- context:\n    cluster: %s\n    namespace: %s\n    user: %s\n  name: %s\ncurrent-context: %s\nkind: Config\n", k.Context, k.Context, k.CurrentNS, k.Context, k.Context, k.Context)}
	}

	return result{out: "error: unknown config command\n", status: 1}
}

// ---- get --------------------------------------------------------------------------------------------------------

func selectorMap(text string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(text, ",") {
		if key, value, found := strings.Cut(strings.TrimSpace(part), "="); found {
			out[strings.TrimSuffix(key, "=")] = strings.TrimPrefix(value, "=")
		}
	}

	return out
}

func labelsText(labels map[string]string) string {
	if len(labels) == 0 {
		return "<none>"
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{}
	for _, key := range keys {
		parts = append(parts, key+"="+labels[key])
	}

	return strings.Join(parts, ",")
}

func (k *K8sState) namespacesFor(parsed *kubeArgs) []string {
	if parsed.allNS {
		names := []string{}
		for name := range k.Namespaces {
			names = append(names, name)
		}
		sort.Strings(names)

		return names
	}

	return []string{parsed.ns(k)}
}

func (k *K8sState) cmdGet(parsed *kubeArgs) result {
	if len(parsed.words) == 0 {
		return result{out: "You must specify the type of resource to get. Use \"kubectl api-resources\" for a complete list of supported resources.\n", status: 1}
	}
	kindWord, _, _ := strings.Cut(parsed.words[0], "/")
	kind, known := kindNames[strings.ToLower(kindWord)]
	if !known {
		return result{out: fmt.Sprintf("error: the server doesn't have a resource type \"%s\"\n", kindWord), status: 1}
	}
	names := parsed.words[1:]
	if strings.Contains(parsed.words[0], "/") {
		names = []string{strings.SplitN(parsed.words[0], "/", 2)[1]}
	}
	namespaces := k.namespacesFor(parsed)
	selector := selectorMap(parsed.selector)
	withNS := parsed.allNS
	if _, ok := k.Namespaces[parsed.ns(k)]; !ok && !parsed.allNS && kind != "namespace" && kind != "node" {
		return result{out: fmt.Sprintf("No resources found in %s namespace.\n", parsed.ns(k))}
	}
	rows := [][]string{}
	objects := []map[string]any{}
	missing := ""
	add := func(namespace string, name string, row []string, object map[string]any) {
		if len(names) > 0 && !contains(names, name) {
			return
		}
		if withNS {
			row = append([]string{namespace}, row...)
		}
		rows = append(rows, row)
		objects = append(objects, object)
	}
	headers := []string{}
	now := k.now()

	for _, namespace := range namespaces {
		switch kind {
		case "pod":
			headers = []string{"NAME", "READY", "STATUS", "RESTARTS", "AGE"}
			if parsed.output == "wide" {
				headers = append(headers, "IP", "NODE", "NOMINATED NODE", "READINESS GATES")
			}
			if parsed.bools["labels"] {
				headers = append(headers, "LABELS")
			}
			for _, pod := range k.Pods {
				if pod.NS != namespace || len(selector) > 0 && !matches(selector, pod.Labels) {
					continue
				}
				view := k.podView(pod)
				add(namespace, pod.Name, k.podRow(pod, view, parsed), k.podObject(pod, view))
			}
		case "deployment":
			headers = []string{"NAME", "READY", "UP-TO-DATE", "AVAILABLE", "AGE"}
			if parsed.bools["labels"] {
				headers = append(headers, "LABELS")
			}
			for _, deployment := range k.Deployments {
				if deployment.NS != namespace {
					continue
				}
				ready, updated := k.deploymentCounts(deployment)
				row := []string{deployment.Name, fmt.Sprintf("%d/%d", ready, deployment.Replicas), strconv.Itoa(updated), strconv.Itoa(ready), shortAge(now.Sub(deployment.Created))}
				if parsed.bools["labels"] {
					row = append(row, "<none>")
				}
				add(namespace, deployment.Name, row, k.deploymentObject(deployment))
			}
		case "replicaset":
			headers = []string{"NAME", "DESIRED", "CURRENT", "READY", "AGE"}
			for _, deployment := range k.Deployments {
				if deployment.NS != namespace {
					continue
				}
				for _, revision := range deployment.Revisions {
					count, ready := 0, 0
					for _, pod := range k.podsOf(deployment) {
						if pod.RSHash == revision.Hash {
							count++
							if k.podView(pod).Ready {
								ready++
							}
						}
					}
					desired := 0
					if revision.Hash == deployment.Revisions[deployment.Current].Hash {
						desired = deployment.Replicas
					}
					add(namespace, deployment.Name+"-"+revision.Hash[:9], []string{deployment.Name + "-" + revision.Hash[:9], strconv.Itoa(desired), strconv.Itoa(count), strconv.Itoa(ready), shortAge(now.Sub(revision.At))}, map[string]any{})
				}
			}
		case "service":
			headers = []string{"NAME", "TYPE", "CLUSTER-IP", "EXTERNAL-IP", "PORT(S)", "AGE"}
			if parsed.output == "wide" {
				headers = append(headers, "SELECTOR")
			}
			for _, service := range k.Services {
				if service.NS != namespace {
					continue
				}
				ports := []string{}
				for _, port := range service.Ports {
					if port.NodePort > 0 {
						ports = append(ports, fmt.Sprintf("%d:%d/TCP", port.Port, port.NodePort))
					} else {
						ports = append(ports, fmt.Sprintf("%d/TCP", port.Port))
					}
				}
				address := firstNonEmpty(service.IP, "None")
				row := []string{service.Name, service.Type, address, "<none>", firstNonEmpty(strings.Join(ports, ","), "<none>"), shortAge(now.Sub(service.Created))}
				if parsed.output == "wide" {
					row = append(row, labelsText(service.Selector))
				}
				add(namespace, service.Name, row, k.serviceObject(service))
			}
		case "endpoints":
			headers = []string{"NAME", "ENDPOINTS", "AGE"}
			for _, service := range k.Services {
				if service.NS != namespace {
					continue
				}
				add(namespace, service.Name, []string{service.Name, k.endpointsText(service), shortAge(now.Sub(service.Created))}, map[string]any{})
			}
		case "configmap":
			headers = []string{"NAME", "DATA", "AGE"}
			for _, config := range k.ConfigMaps {
				if config.NS != namespace {
					continue
				}
				add(namespace, config.Name, []string{config.Name, strconv.Itoa(len(config.Data)), shortAge(now.Sub(config.Created))}, k.configObject(config))
			}
		case "namespace":
			headers = []string{"NAME", "STATUS", "AGE"}
			list := []string{}
			for name := range k.Namespaces {
				list = append(list, name)
			}
			sort.Strings(list)
			for _, name := range list {
				if len(names) > 0 && !contains(names, name) {
					continue
				}
				rows = append(rows, []string{name, "Active", shortAge(now.Sub(k.Namespaces[name]))})
				objects = append(objects, map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": name}})
			}
		case "node":
			headers = []string{"NAME", "STATUS", "ROLES", "AGE", "VERSION"}
			rows = append(rows, []string{"gotham-node", "Ready", "control-plane", "30d", "v1.29.2"})
		case "event":
			headers = []string{"LAST SEEN", "TYPE", "REASON", "OBJECT", "MESSAGE"}
			for _, line := range k.eventRows(namespace) {
				rows = append(rows, line)
			}
		case "all":
			return k.cmdGetAll(parsed, namespace)
		}
	}
	for _, name := range names {
		found := false
		for _, row := range rows {
			if row[0] == name || len(row) > 1 && parsed.allNS && row[1] == name {
				found = true
			}
		}
		if !found && kind != "event" {
			missing += fmt.Sprintf("Error from server (NotFound): %s \"%s\" not found\n", map[string]string{"pod": "pods", "deployment": "deployments.apps", "service": "services", "configmap": "configmaps", "namespace": "namespaces", "endpoints": "endpoints"}[kind], name)
		}
	}
	if withNS {
		headers = append([]string{"NAMESPACE"}, headers...)
	}
	if len(rows) == 0 {
		if missing != "" {
			return result{out: missing, status: 1}
		}
		if parsed.bools["ignore"] {
			return result{}
		}

		return result{out: fmt.Sprintf("No resources found in %s namespace.\n", parsed.ns(k))}
	}
	switch parsed.output {
	case "name":
		out := strings.Builder{}
		prefix := map[string]string{"pod": "pod/", "deployment": "deployment.apps/", "service": "service/", "configmap": "configmap/", "namespace": "namespace/"}[kind]
		for _, row := range rows {
			out.WriteString(prefix + row[0] + "\n")
		}

		return result{out: out.String() + missing}
	case "yaml", "json":
		if len(objects) == 0 {
			return result{out: "error: output format is not available for this resource in the lab\n", status: 1}
		}
		var payload any = objects[0]
		if len(objects) > 1 || len(names) == 0 {
			payload = map[string]any{"apiVersion": "v1", "kind": "List", "items": objects}
		}
		if parsed.output == "json" {
			encoded, _ := json.MarshalIndent(payload, "", "    ")

			return result{out: string(encoded) + "\n" + missing}
		}
		encoded, _ := yaml.Marshal(payload)

		return result{out: string(encoded) + missing}
	}
	if parsed.bools["noheaders"] {
		return result{out: table(rows) + missing}
	}

	return result{out: table(append([][]string{headers}, rows...)) + missing, status: btoi(missing != "")}
}

func (k *K8sState) podRow(pod *K8sPod, view PodView, parsed *kubeArgs) []string {
	ready := "0/1"
	if view.Ready {
		ready = "1/1"
	}
	restarts := strconv.Itoa(view.Restarts)
	if view.Restarts > 0 {
		restarts = fmt.Sprintf("%d (%s ago)", view.Restarts, shortAge(view.RestartAgo))
	}
	row := []string{pod.Name, ready, view.Status, restarts, shortAge(view.Age)}
	if parsed.output == "wide" {
		ip := pod.IP
		node := "gotham-node"
		if view.Status == "Pending" {
			ip, node = "<none>", "<none>"
		}
		row = append(row, ip, node, "<none>", "<none>")
	}
	if parsed.bools["labels"] {
		row = append(row, labelsText(pod.Labels))
	}

	return row
}

func (k *K8sState) deploymentCounts(deployment *K8sDeployment) (ready int, updated int) {
	current := deployment.Revisions[deployment.Current].Hash
	for _, pod := range k.podsOf(deployment) {
		if k.podView(pod).Ready {
			ready++
		}
		if pod.RSHash == current {
			updated++
		}
	}

	return ready, updated
}

func (k *K8sState) endpointsText(service *K8sService) string {
	ready, _ := k.endpointsOf(service)
	if len(ready) == 0 || len(service.Ports) == 0 {
		return "<none>"
	}
	parts := []string{}
	for _, pod := range ready {
		parts = append(parts, fmt.Sprintf("%s:%d", pod.IP, service.Ports[0].TargetPort))
	}
	if len(parts) > 3 {
		return strings.Join(parts[:3], ",") + fmt.Sprintf(" + %d more...", len(parts)-3)
	}

	return strings.Join(parts, ",")
}

func (k *K8sState) eventRows(namespace string) [][]string {
	rows := [][]string{}
	type item struct {
		age  time.Duration
		line []string
	}
	items := []item{}
	for _, pod := range k.Pods {
		if pod.NS != namespace {
			continue
		}
		view := k.podView(pod)
		seen := map[string]bool{}
		for _, event := range view.Events {
			key := event.Reason + event.Message
			if seen[key] || event.Type == "Normal" && view.Status != "Running" && event.Reason == "Scheduled" && false {
				continue
			}
			seen[key] = true
			items = append(items, item{event.Age, []string{shortAge(event.Age), event.Type, event.Reason, "pod/" + pod.Name, event.Message}})
		}
	}
	sort.SliceStable(items, func(left int, right int) bool { return items[left].age > items[right].age })
	for _, entry := range items {
		rows = append(rows, entry.line)
	}

	return rows
}

func (k *K8sState) cmdGetAll(parsed *kubeArgs, namespace string) result {
	out := strings.Builder{}
	sub := &kubeArgs{words: []string{"pods"}, namespace: namespace, flags: parsed.flags, bools: parsed.bools}
	pods := k.cmdGet(sub)
	if !strings.HasPrefix(pods.out, "No resources") {
		for _, line := range strings.Split(strings.TrimRight(pods.out, "\n"), "\n") {
			if strings.HasPrefix(line, "NAME") {
				out.WriteString(line + "\n")
			} else {
				out.WriteString("pod/" + line + "\n")
			}
		}
		out.WriteString("\n")
	}
	for _, kind := range []string{"service", "deployment"} {
		sub = &kubeArgs{words: []string{kind}, namespace: namespace, flags: parsed.flags, bools: parsed.bools}
		listing := k.cmdGet(sub)
		if strings.HasPrefix(listing.out, "No resources") {
			continue
		}
		prefix := map[string]string{"service": "service/", "deployment": "deployment.apps/"}[kind]
		for _, line := range strings.Split(strings.TrimRight(listing.out, "\n"), "\n") {
			if strings.HasPrefix(line, "NAME") {
				out.WriteString(line + "\n")
			} else {
				out.WriteString(prefix + line + "\n")
			}
		}
		out.WriteString("\n")
	}
	if out.Len() == 0 {
		return result{out: fmt.Sprintf("No resources found in %s namespace.\n", namespace)}
	}

	return result{out: out.String()}
}

// objects for -o yaml and -o json.
func (k *K8sState) podObject(pod *K8sPod, view PodView) map[string]any {
	return map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": pod.Name, "namespace": pod.NS, "labels": pod.Labels}, "spec": map[string]any{"containers": []any{k.containerObject(pod.T)}}, "status": map[string]any{"phase": view.Phase, "podIP": pod.IP}}
}

func (k *K8sState) containerObject(template K8sTemplate) map[string]any {
	container := map[string]any{"name": "app", "image": template.Image}
	env := []any{}
	keys := make([]string, 0, len(template.Env))
	for key := range template.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, map[string]any{"name": key, "value": template.Env[key]})
	}
	if len(env) > 0 {
		container["env"] = env
	}
	resources := map[string]any{}
	if template.ReqMemMB > 0 {
		resources["requests"] = map[string]any{"memory": fmt.Sprintf("%dMi", template.ReqMemMB)}
	}
	if template.LimMemMB > 0 {
		resources["limits"] = map[string]any{"memory": fmt.Sprintf("%dMi", template.LimMemMB)}
	}
	if len(resources) > 0 {
		container["resources"] = resources
	}
	if template.HasProbe {
		container["readinessProbe"] = map[string]any{"httpGet": map[string]any{"path": template.ProbePath, "port": template.ProbePort}}
	}

	return container
}

func (k *K8sState) deploymentObject(deployment *K8sDeployment) map[string]any {
	template := deployment.template()
	ready, updated := k.deploymentCounts(deployment)

	return map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": deployment.Name, "namespace": deployment.NS, "generation": deployment.Generation},
		"spec":   map[string]any{"replicas": deployment.Replicas, "selector": map[string]any{"matchLabels": deployment.Selector}, "template": map[string]any{"metadata": map[string]any{"labels": template.Labels}, "spec": map[string]any{"containers": []any{k.containerObject(template)}}}},
		"status": map[string]any{"replicas": deployment.Replicas, "readyReplicas": ready, "updatedReplicas": updated}}
}

func (k *K8sState) serviceObject(service *K8sService) map[string]any {
	ports := []any{}
	for _, port := range service.Ports {
		item := map[string]any{"port": port.Port, "targetPort": port.TargetPort, "protocol": "TCP"}
		if port.Name != "" {
			item["name"] = port.Name
		}
		if port.NodePort > 0 {
			item["nodePort"] = port.NodePort
		}
		ports = append(ports, item)
	}

	return map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": service.Name, "namespace": service.NS}, "spec": map[string]any{"type": service.Type, "selector": service.Selector, "ports": ports, "clusterIP": firstNonEmpty(service.IP, "None")}}
}

func (k *K8sState) configObject(config *K8sConfigMap) map[string]any {
	return map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": config.Name, "namespace": config.NS}, "data": config.Data}
}

// ---- describe ---------------------------------------------------------------------------------------------------

func eventTable(events []K8sEvent) string {
	if len(events) == 0 {
		return "Events:                      <none>\n"
	}
	rows := [][]string{{"  Type", "Reason", "Age", "From", "Message"}, {"  ----", "------", "----", "----", "-------"}}
	seen := map[string]bool{}
	for _, event := range events {
		key := event.Reason + event.Message
		if seen[key] {
			continue
		}
		seen[key] = true
		rows = append(rows, []string{"  " + event.Type, event.Reason, shortAge(event.Age), event.From, event.Message})
	}

	return "Events:\n" + table(rows)
}

func (k *K8sState) cmdDescribe(parsed *kubeArgs) result {
	if len(parsed.words) < 1 {
		return result{out: "You must specify the type of resource to describe.\n", status: 1}
	}
	kindWord, name, _ := strings.Cut(parsed.words[0], "/")
	if name == "" && len(parsed.words) > 1 {
		name = parsed.words[1]
	}
	kind, known := kindNames[strings.ToLower(kindWord)]
	if !known {
		return result{out: fmt.Sprintf("error: the server doesn't have a resource type \"%s\"\n", kindWord), status: 1}
	}
	namespace := parsed.ns(k)
	notFound := func(plural string) result {
		return result{out: fmt.Sprintf("Error from server (NotFound): %s \"%s\" not found\n", plural, name), status: 1}
	}
	switch kind {
	case "pod":
		for _, pod := range k.Pods {
			if pod.NS == namespace && (pod.Name == name || name == "" || strings.HasPrefix(pod.Name, name) && len(parsed.words) == 1 && false) {
				return result{out: k.describePod(pod)}
			}
		}

		return notFound("pods")
	case "deployment":
		for _, deployment := range k.Deployments {
			if deployment.NS == namespace && deployment.Name == name {
				return result{out: k.describeDeployment(deployment)}
			}
		}

		return notFound("deployments.apps")
	case "service":
		for _, service := range k.Services {
			if service.NS == namespace && service.Name == name {
				return result{out: k.describeService(service)}
			}
		}

		return notFound("services")
	case "configmap":
		if config := k.configMap(namespace, name); config != nil {
			out := strings.Builder{}
			out.WriteString(fmt.Sprintf("Name:         %s\nNamespace:    %s\nLabels:       <none>\nAnnotations:  <none>\n\nData\n====\n", config.Name, config.NS))
			keys := []string{}
			for key := range config.Data {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				out.WriteString(fmt.Sprintf("%s:\n----\n%s\n\n", key, config.Data[key]))
			}
			out.WriteString("\nBinaryData\n====\n\nEvents:  <none>\n")

			return result{out: out.String()}
		}

		return notFound("configmaps")
	case "node":
		return result{out: fmt.Sprintf("Name:               gotham-node\nRoles:              control-plane\nCapacity:\n  cpu:     %dm\n  memory:  %dMi\nAllocatable:\n  cpu:     %dm\n  memory:  %dMi\n", k.NodeCPU, k.NodeMemMB, k.NodeCPU, k.NodeMemMB)}
	}

	return result{out: "error: describe is not available for this resource in the lab\n", status: 1}
}

func (k *K8sState) describePod(pod *K8sPod) string {
	view := k.podView(pod)
	out := strings.Builder{}
	node := "gotham-node/192.168.49.2"
	ip := pod.IP
	if view.Status == "Pending" {
		node, ip = "<none>", ""
	}
	out.WriteString(fmt.Sprintf("Name:             %s\nNamespace:        %s\nPriority:         0\nService Account:  default\nNode:             %s\nLabels:           %s\nStatus:           %s\nIP:               %s\n", pod.Name, pod.NS, node, strings.ReplaceAll(labelsText(pod.Labels), ",", "\n                  "), view.Phase, ip))
	if pod.Owner != "" {
		out.WriteString(fmt.Sprintf("Controlled By:    ReplicaSet/%s-%s\n", pod.Owner, pod.RSHash[:9]))
	}
	out.WriteString("Containers:\n  app:\n")
	out.WriteString(fmt.Sprintf("    Image:          %s\n", pod.T.Image))
	if view.Listens > 0 {
		out.WriteString(fmt.Sprintf("    Port:           %d/TCP\n", view.Listens))
	}
	state := "Waiting\n      Reason:       " + view.Status
	switch view.Status {
	case "Running":
		state = "Running\n      Started:      " + k.now().Add(-view.Age).Format("Mon, 02 Jan 2006 15:04:05 -0700")
	case "Completed":
		state = "Terminated\n      Reason:       Completed\n      Exit Code:    0"
	case "Pending":
		state = "Waiting\n      Reason:       PodInitializing"
	}
	out.WriteString("    State:          " + state + "\n")
	if view.LastReason != "" {
		out.WriteString(fmt.Sprintf("    Last State:     Terminated\n      Reason:       %s\n      Exit Code:    %d\n", view.LastReason, view.LastExit))
	}
	ready := "False"
	if view.Ready {
		ready = "True"
	}
	out.WriteString(fmt.Sprintf("    Ready:          %s\n    Restart Count:  %d\n", ready, view.Restarts))
	if pod.T.LimMemMB > 0 || pod.T.LimCPU > 0 {
		out.WriteString("    Limits:\n")
		if pod.T.LimCPU > 0 {
			out.WriteString(fmt.Sprintf("      cpu:     %dm\n", pod.T.LimCPU))
		}
		if pod.T.LimMemMB > 0 {
			out.WriteString(fmt.Sprintf("      memory:  %dMi\n", pod.T.LimMemMB))
		}
	}
	if pod.T.ReqMemMB > 0 || pod.T.ReqCPU > 0 {
		out.WriteString("    Requests:\n")
		if pod.T.ReqCPU > 0 {
			out.WriteString(fmt.Sprintf("      cpu:        %dm\n", pod.T.ReqCPU))
		}
		if pod.T.ReqMemMB > 0 {
			out.WriteString(fmt.Sprintf("      memory:     %dMi\n", pod.T.ReqMemMB))
		}
	}
	if pod.T.HasProbe {
		out.WriteString(fmt.Sprintf("    Readiness:      http-get http://:%d%s delay=0s timeout=1s period=10s #success=1 #failure=3\n", pod.T.ProbePort, pod.T.ProbePath))
	}
	out.WriteString("    Environment:\n")
	envKeys := []string{}
	for key := range pod.T.Env {
		envKeys = append(envKeys, key)
	}
	sort.Strings(envKeys)
	for _, key := range envKeys {
		out.WriteString(fmt.Sprintf("      %s:  %s\n", key, pod.T.Env[key]))
	}
	for _, name := range pod.T.EnvFrom {
		out.WriteString(fmt.Sprintf("      Environment Variables from:\n      %s  ConfigMap  Optional: false\n", name))
	}
	for _, ref := range pod.T.KeyRefs {
		out.WriteString(fmt.Sprintf("      %s:  <set to the key '%s' of config map '%s'>  Optional: false\n", ref.Var, ref.Key, ref.Config))
	}
	if len(envKeys) == 0 && len(pod.T.EnvFrom) == 0 && len(pod.T.KeyRefs) == 0 {
		out.WriteString("      <none>\n")
	}
	conditions := "Initialized True\n  Ready           " + ready + "\n  ContainersReady " + ready + "\n  PodScheduled    " + map[bool]string{true: "False", false: "True"}[view.Status == "Pending"]
	out.WriteString("Conditions:\n  Type            Status\n  " + conditions + "\n")
	out.WriteString(eventTable(view.Events))

	return out.String()
}

func (k *K8sState) describeDeployment(deployment *K8sDeployment) string {
	template := deployment.template()
	ready, updated := k.deploymentCounts(deployment)
	out := strings.Builder{}
	out.WriteString(fmt.Sprintf("Name:                   %s\nNamespace:              %s\nCreationTimestamp:      %s\nLabels:                 <none>\nSelector:               %s\nReplicas:               %d desired | %d updated | %d total | %d available | %d unavailable\nStrategyType:           RollingUpdate\nRollingUpdateStrategy:  25%% max unavailable, 25%% max surge\n", deployment.Name, deployment.NS, deployment.Created.Format("Mon, 02 Jan 2006 15:04:05 -0700"), labelsText(deployment.Selector), deployment.Replicas, updated, len(k.podsOf(deployment)), ready, deployment.Replicas-ready))
	out.WriteString("Pod Template:\n  Labels:  " + labelsText(template.Labels) + "\n  Containers:\n   app:\n    Image:      " + template.Image + "\n")
	if template.LimMemMB > 0 {
		out.WriteString(fmt.Sprintf("    Limits:\n      memory:  %dMi\n", template.LimMemMB))
	}
	if template.ReqMemMB > 0 {
		out.WriteString(fmt.Sprintf("    Requests:\n      memory:  %dMi\n", template.ReqMemMB))
	}
	if template.HasProbe {
		out.WriteString(fmt.Sprintf("    Readiness:  http-get http://:%d%s delay=0s timeout=1s period=10s\n", template.ProbePort, template.ProbePath))
	}
	out.WriteString("    Environment:\n")
	keys := []string{}
	for key := range template.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out.WriteString(fmt.Sprintf("      %s:  %s\n", key, template.Env[key]))
	}
	if len(keys) == 0 && len(template.EnvFrom) == 0 {
		out.WriteString("      <none>\n")
	}
	out.WriteString(fmt.Sprintf("NewReplicaSet:   %s-%s (%d/%d replicas created)\nEvents:          <none>\n", deployment.Name, deployment.Revisions[deployment.Current].Hash[:9], updated, deployment.Replicas))

	return out.String()
}

func (k *K8sState) describeService(service *K8sService) string {
	ready, notReady := k.endpointsOf(service)
	out := strings.Builder{}
	out.WriteString(fmt.Sprintf("Name:                     %s\nNamespace:                %s\nLabels:                   <none>\nAnnotations:              <none>\nSelector:                 %s\nType:                     %s\nIP Family Policy:         SingleStack\nIP:                       %s\n", service.Name, service.NS, labelsText(service.Selector), service.Type, firstNonEmpty(service.IP, "None")))
	for _, port := range service.Ports {
		out.WriteString(fmt.Sprintf("Port:                     %s  %d/TCP\nTargetPort:               %d/TCP\n", firstNonEmpty(port.Name, "<unset>"), port.Port, port.TargetPort))
		if port.NodePort > 0 {
			out.WriteString(fmt.Sprintf("NodePort:                 %s  %d/TCP\n", firstNonEmpty(port.Name, "<unset>"), port.NodePort))
		}
	}
	out.WriteString("Endpoints:                " + k.endpointsText(service) + "\n")
	if len(notReady) > 0 && len(ready) == 0 {
		out.WriteString("Endpoints (not ready):    pods exist but are not ready\n")
	}
	out.WriteString("Session Affinity:         None\nEvents:                   <none>\n")

	return out.String()
}

// ---- logs -------------------------------------------------------------------------------------------------------

func (k *K8sState) findPod(namespace string, name string) *K8sPod {
	kindWord, target, hasKind := strings.Cut(name, "/")
	if hasKind && (kindWord == "deployment" || kindWord == "deploy") {
		for _, deployment := range k.Deployments {
			if deployment.NS == namespace && deployment.Name == target {
				pods := k.podsOf(deployment)
				if len(pods) > 0 {
					return pods[0]
				}
			}
		}

		return nil
	}
	if hasKind && kindWord == "pod" {
		name = target
	}
	for _, pod := range k.Pods {
		if pod.NS == namespace && pod.Name == name {
			return pod
		}
	}

	return nil
}

func (k *K8sState) cmdLogs(parsed *kubeArgs) result {
	if len(parsed.words) == 0 && parsed.selector == "" {
		return result{out: "error: expected 'logs [-f] [-p] (POD | TYPE/NAME) [-c CONTAINER]'.\nPOD or TYPE/NAME is a required argument for the logs command\n", status: 1}
	}
	var pod *K8sPod
	namespace := parsed.ns(k)
	if parsed.selector != "" {
		for _, candidate := range k.Pods {
			if candidate.NS == namespace && matches(selectorMap(parsed.selector), candidate.Labels) {
				pod = candidate
				break
			}
		}
	} else {
		pod = k.findPod(namespace, parsed.words[0])
	}
	if pod == nil {
		name := ""
		if len(parsed.words) > 0 {
			name = parsed.words[0]
		}

		return result{out: fmt.Sprintf("Error from server (NotFound): pods \"%s\" not found\n", name), status: 1}
	}
	view := k.podView(pod)
	switch view.Status {
	case "ImagePullBackOff", "ErrImagePull":
		return result{out: fmt.Sprintf("Error from server (BadRequest): container \"app\" in pod \"%s\" is waiting to start: trying and failing to pull image\n", pod.Name), status: 1}
	case "CreateContainerConfigError":
		return result{out: fmt.Sprintf("Error from server (BadRequest): container \"app\" in pod \"%s\" is waiting to start: CreateContainerConfigError\n", pod.Name), status: 1}
	case "Pending", "ContainerCreating":
		return result{out: fmt.Sprintf("Error from server (BadRequest): container \"app\" in pod \"%s\" is waiting to start: ContainerCreating\n", pod.Name), status: 1}
	}
	lines := view.Logs
	if parsed.bools["previous"] {
		if view.Restarts == 0 && len(view.Previous) == 0 {
			return result{out: fmt.Sprintf("Error from server (BadRequest): previous terminated container \"app\" in pod \"%s\" not found\n", pod.Name), status: 1}
		}
		if len(view.Previous) > 0 {
			lines = view.Previous
		}
	}
	if tail := atoi(parsed.flags["tail"]); tail > 0 && tail < len(lines) {
		lines = lines[len(lines)-tail:]
	}
	if len(lines) == 0 {
		return result{}
	}

	return result{out: strings.Join(lines, "\n") + "\n"}
}

// ---- apply, delete, set, scale, patch, run ------------------------------------------------------------------------

func (k *K8sState) cmdApply(c *cmd, sub string, parsed *kubeArgs) result {
	if sub == "create" && len(parsed.words) >= 2 {
		switch kindNames[parsed.words[0]] {
		case "namespace":
			name := parsed.words[1]
			if _, found := k.Namespaces[name]; found {
				return result{out: fmt.Sprintf("Error from server (AlreadyExists): namespaces \"%s\" already exists\n", name), status: 1}
			}
			k.Namespaces[name] = k.now()

			return result{out: "namespace/" + name + " created\n"}
		case "configmap":
			data := map[string]string{}
			for _, pair := range strings.Split(parsed.flags["from-literal"], "\n") {
				if key, value, ok := strings.Cut(pair, "="); ok {
					data[key] = value
				}
			}
			namespace := parsed.ns(k)
			if k.configMap(namespace, parsed.words[1]) != nil {
				return result{out: fmt.Sprintf("Error from server (AlreadyExists): configmaps \"%s\" already exists\n", parsed.words[1]), status: 1}
			}
			k.ConfigMaps = append(k.ConfigMaps, &K8sConfigMap{NS: namespace, Name: parsed.words[1], Data: data, Created: k.now()})

			return result{out: "configmap/" + parsed.words[1] + " created\n"}
		}
	}
	if len(parsed.files) == 0 {
		return result{out: fmt.Sprintf("error: must specify one of -f and -k\n"), status: 1}
	}
	out := strings.Builder{}
	for _, file := range parsed.files {
		full := c.abs(file)
		text, found := c.machine().ReadFile(full)
		if !found {
			return result{out: fmt.Sprintf("error: the path \"%s\" does not exist\n", file), status: 1}
		}
		lines, problem := k.apply(text, parsed.ns(k))
		for _, line := range lines {
			out.WriteString(line + "\n")
		}
		if problem != "" {
			out.WriteString(problem + "\n")

			return result{out: out.String(), status: 1}
		}
	}

	return result{out: out.String()}
}

func (k *K8sState) cmdDelete(c *cmd, parsed *kubeArgs) result {
	namespace := parsed.ns(k)
	if len(parsed.files) > 0 {
		out := strings.Builder{}
		for _, file := range parsed.files {
			text, found := c.machine().ReadFile(c.abs(file))
			if !found {
				return result{out: fmt.Sprintf("error: the path \"%s\" does not exist\n", file), status: 1}
			}
			for _, line := range deletedByManifest(k, text, namespace) {
				out.WriteString(line + "\n")
			}
		}

		return result{out: out.String()}
	}
	if len(parsed.words) < 1 {
		return result{out: "error: You must provide one or more resources by argument or filename.\n", status: 1}
	}
	kindWord, name, _ := strings.Cut(parsed.words[0], "/")
	kind, known := kindNames[strings.ToLower(kindWord)]
	if !known {
		return result{out: fmt.Sprintf("error: the server doesn't have a resource type \"%s\"\n", kindWord), status: 1}
	}
	names := []string{}
	if name != "" {
		names = append(names, name)
	}
	names = append(names, parsed.words[1:]...)
	out := strings.Builder{}
	status := 0
	for _, target := range names {
		line, ok := k.deleteOne(kind, namespace, target)
		out.WriteString(line + "\n")
		if !ok {
			status = 1
		}
	}
	if parsed.bools["everything"] && len(names) == 0 {
		switch kind {
		case "pod":
			for _, pod := range append([]*K8sPod{}, k.Pods...) {
				if pod.NS == namespace {
					line, _ := k.deleteOne("pod", namespace, pod.Name)
					out.WriteString(line + "\n")
				}
			}
		case "deployment":
			for _, deployment := range append([]*K8sDeployment{}, k.Deployments...) {
				if deployment.NS == namespace {
					line, _ := k.deleteOne("deployment", namespace, deployment.Name)
					out.WriteString(line + "\n")
				}
			}
		}
	}

	return result{out: out.String(), status: status}
}

func deletedByManifest(k *K8sState, text string, namespace string) []string {
	lines := []string{}
	for _, document := range strings.Split(text, "\n---") {
		var parsed map[string]any
		if err := yaml.Unmarshal([]byte(document), &parsed); err != nil || parsed == nil {
			continue
		}
		kind := strings.ToLower(asString(parsed["kind"]))
		name := asString(dig(parsed, "metadata", "name"))
		if mapped, ok := kindNames[kind]; ok {
			line, _ := k.deleteOne(mapped, firstNonEmpty(asString(dig(parsed, "metadata", "namespace")), namespace), name)
			lines = append(lines, line)
		}
	}

	return lines
}

func (k *K8sState) deleteOne(kind string, namespace string, name string) (string, bool) {
	switch kind {
	case "pod":
		for _, pod := range k.Pods {
			if pod.NS == namespace && pod.Name == name {
				k.removePod(pod)
				// A deployment replaces a pod that was deleted.
				for _, deployment := range k.Deployments {
					if deployment.NS == namespace && deployment.Name == pod.Owner {
						k.reconcile(deployment)
					}
				}

				return fmt.Sprintf("pod \"%s\" deleted", name), true
			}
		}

		return fmt.Sprintf("Error from server (NotFound): pods \"%s\" not found", name), false
	case "deployment":
		for index, deployment := range k.Deployments {
			if deployment.NS == namespace && deployment.Name == name {
				for _, pod := range k.podsOf(deployment) {
					k.removePod(pod)
				}
				k.Deployments = append(k.Deployments[:index], k.Deployments[index+1:]...)

				return fmt.Sprintf("deployment.apps \"%s\" deleted", name), true
			}
		}

		return fmt.Sprintf("Error from server (NotFound): deployments.apps \"%s\" not found", name), false
	case "service":
		for index, service := range k.Services {
			if service.NS == namespace && service.Name == name {
				k.Services = append(k.Services[:index], k.Services[index+1:]...)

				return fmt.Sprintf("service \"%s\" deleted", name), true
			}
		}

		return fmt.Sprintf("Error from server (NotFound): services \"%s\" not found", name), false
	case "configmap":
		for index, config := range k.ConfigMaps {
			if config.NS == namespace && config.Name == name {
				k.ConfigMaps = append(k.ConfigMaps[:index], k.ConfigMaps[index+1:]...)

				return fmt.Sprintf("configmap \"%s\" deleted", name), true
			}
		}

		return fmt.Sprintf("Error from server (NotFound): configmaps \"%s\" not found", name), false
	case "namespace":
		if _, found := k.Namespaces[name]; !found {
			return fmt.Sprintf("Error from server (NotFound): namespaces \"%s\" not found", name), false
		}
		delete(k.Namespaces, name)
		for _, pod := range append([]*K8sPod{}, k.Pods...) {
			if pod.NS == name {
				k.removePod(pod)
			}
		}
		keptDeployments := k.Deployments[:0]
		for _, deployment := range k.Deployments {
			if deployment.NS != name {
				keptDeployments = append(keptDeployments, deployment)
			}
		}
		k.Deployments = keptDeployments
		keptServices := k.Services[:0]
		for _, service := range k.Services {
			if service.NS != name {
				keptServices = append(keptServices, service)
			}
		}
		k.Services = keptServices
		keptConfigs := k.ConfigMaps[:0]
		for _, config := range k.ConfigMaps {
			if config.NS != name {
				keptConfigs = append(keptConfigs, config)
			}
		}
		k.ConfigMaps = keptConfigs

		return fmt.Sprintf("namespace \"%s\" deleted", name), true
	}

	return "error: delete is not available for this resource in the lab", false
}

// deploymentFrom reads "deployment/name" or "deployment name" from the words.
func (k *K8sState) deploymentFrom(parsed *kubeArgs, skip int) (*K8sDeployment, string) {
	if len(parsed.words) <= skip {
		return nil, "error: resource name may not be empty"
	}
	kindWord, name, hasSlash := strings.Cut(parsed.words[skip], "/")
	if !hasSlash {
		if len(parsed.words) <= skip+1 {
			return nil, "error: resource name may not be empty"
		}
		name = parsed.words[skip+1]
	}
	if mapped := kindNames[kindWord]; mapped != "deployment" {
		return nil, fmt.Sprintf("error: the lab supports deployments here, not \"%s\"", kindWord)
	}
	for _, deployment := range k.Deployments {
		if deployment.NS == parsed.ns(k) && deployment.Name == name {
			return deployment, ""
		}
	}

	return nil, fmt.Sprintf("Error from server (NotFound): deployments.apps \"%s\" not found", name)
}

func (k *K8sState) changeTemplate(deployment *K8sDeployment, change func(template *K8sTemplate)) {
	template := deployment.template()
	template.Env = copyMap(template.Env)
	template.Labels = copyMap(template.Labels)
	template.NodeSelector = copyMap(template.NodeSelector)
	template.EnvFrom = append([]string{}, template.EnvFrom...)
	template.KeyRefs = append([]K8sKeyRef{}, template.KeyRefs...)
	change(&template)
	deployment.Generation++
	deployment.setTemplate(template, k.now())
	k.reconcile(deployment)
}

func copyMap(source map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range source {
		out[key] = value
	}

	return out
}

func (k *K8sState) cmdSet(parsed *kubeArgs) result {
	if len(parsed.words) < 2 {
		return result{out: "error: required resource not specified\n", status: 1}
	}
	what := parsed.words[0]
	deployment, problem := k.deploymentFrom(parsed, 1)
	if problem != "" {
		return result{out: problem + "\n", status: 1}
	}
	rest := parsed.words[2:]
	if !strings.Contains(parsed.words[1], "/") {
		rest = parsed.words[3:]
	}
	switch what {
	case "image":
		if len(rest) == 0 {
			return result{out: "error: at least one image update is required\n", status: 1}
		}
		_, image, found := strings.Cut(rest[0], "=")
		if !found {
			return result{out: "error: all image arguments must be of the form CONTAINER_NAME=IMAGE\n", status: 1}
		}
		k.changeTemplate(deployment, func(template *K8sTemplate) { template.Image = image })

		return result{out: "deployment.apps/" + deployment.Name + " image updated\n"}
	case "env":
		pairs := append([]string{}, rest...)
		if extra := parsed.flags["env"]; extra != "" {
			pairs = append(pairs, strings.Split(extra, "\n")...)
		}
		if len(pairs) == 0 {
			return result{out: "error: at least one environment variable must be provided\n", status: 1}
		}
		k.changeTemplate(deployment, func(template *K8sTemplate) {
			for _, pair := range pairs {
				if strings.HasSuffix(pair, "-") {
					delete(template.Env, strings.TrimSuffix(pair, "-"))
					continue
				}
				key, value, _ := strings.Cut(pair, "=")
				template.Env[key] = value
			}
		})

		return result{out: "deployment.apps/" + deployment.Name + " env updated\n"}
	case "resources":
		k.changeTemplate(deployment, func(template *K8sTemplate) {
			for _, pair := range strings.Split(parsed.flags["limits"], ",") {
				if key, value, ok := strings.Cut(pair, "="); ok && key == "memory" {
					template.LimMemMB = quantityMB(value)
				}
				if key, value, ok := strings.Cut(pair, "="); ok && key == "cpu" {
					template.LimCPU = quantityCPU(value)
				}
			}
			for _, pair := range strings.Split(parsed.flags["requests"], ",") {
				if key, value, ok := strings.Cut(pair, "="); ok && key == "memory" {
					template.ReqMemMB = quantityMB(value)
				}
				if key, value, ok := strings.Cut(pair, "="); ok && key == "cpu" {
					template.ReqCPU = quantityCPU(value)
				}
			}
		})

		return result{out: "deployment.apps/" + deployment.Name + " resource requirements updated\n"}
	}

	return result{out: fmt.Sprintf("error: unknown set command \"%s\"\n", what), status: 1}
}

func (k *K8sState) cmdScale(parsed *kubeArgs) result {
	deployment, problem := k.deploymentFrom(parsed, 0)
	if problem != "" {
		return result{out: problem + "\n", status: 1}
	}
	count, err := strconv.Atoi(parsed.flags["replicas"])
	if err != nil || count < 0 {
		return result{out: "error: required flag(s) \"replicas\" not set\n", status: 1}
	}
	deployment.Replicas = count
	deployment.Generation++
	k.reconcile(deployment)

	return result{out: "deployment.apps/" + deployment.Name + " scaled\n"}
}

func (k *K8sState) cmdPatch(parsed *kubeArgs) result {
	if len(parsed.words) < 1 {
		return result{out: "error: required resource not specified\n", status: 1}
	}
	kindWord, name, _ := strings.Cut(parsed.words[0], "/")
	if name == "" && len(parsed.words) > 1 {
		name = parsed.words[1]
	}
	var patch map[string]any
	if err := json.Unmarshal([]byte(parsed.flags["patch"]), &patch); err != nil {
		return result{out: "error: unable to parse \"" + parsed.flags["patch"] + "\": " + err.Error() + "\n", status: 1}
	}
	namespace := parsed.ns(k)
	switch kindNames[kindWord] {
	case "service":
		for _, service := range k.Services {
			if service.NS == namespace && service.Name == name {
				if selector := dig(patch, "spec", "selector"); selector != nil {
					for key, value := range stringMap(selector) {
						service.Selector[key] = value
					}
				}
				if ports, ok := dig(patch, "spec", "ports").([]any); ok && len(ports) > 0 && len(service.Ports) > 0 {
					if target := dig(ports[0], "targetPort"); target != nil {
						service.Ports[0].TargetPort = atoi(asString(target))
					}
				}
				service.Hash = hash(service.Hash + parsed.flags["patch"])

				return result{out: "service/" + name + " patched\n"}
			}
		}

		return result{out: fmt.Sprintf("Error from server (NotFound): services \"%s\" not found\n", name), status: 1}
	case "deployment":
		for _, deployment := range k.Deployments {
			if deployment.NS == namespace && deployment.Name == name {
				if replicas := dig(patch, "spec", "replicas"); replicas != nil {
					deployment.Replicas = atoi(asString(replicas))
					k.reconcile(deployment)
				}

				return result{out: "deployment.apps/" + name + " patched\n"}
			}
		}

		return result{out: fmt.Sprintf("Error from server (NotFound): deployments.apps \"%s\" not found\n", name), status: 1}
	case "configmap":
		if config := k.configMap(namespace, name); config != nil {
			for key, value := range stringMap(patch["data"]) {
				config.Data[key] = value
			}
			config.Hash = hash(config.Hash + parsed.flags["patch"])

			return result{out: "configmap/" + name + " patched\n"}
		}
	}

	return result{out: "error: patch is not available for this resource in the lab\n", status: 1}
}

func (k *K8sState) cmdRun(parsed *kubeArgs) result {
	if len(parsed.words) < 1 || parsed.flags["image"] == "" {
		return result{out: "error: NAME is required for run\n", status: 1}
	}
	name := parsed.words[0]
	namespace := parsed.ns(k)
	for _, pod := range k.Pods {
		if pod.NS == namespace && pod.Name == name {
			return result{out: fmt.Sprintf("Error from server (AlreadyExists): pods \"%s\" already exists\n", name), status: 1}
		}
	}
	template := K8sTemplate{Labels: map[string]string{"run": name}, Image: parsed.flags["image"], Env: map[string]string{}, RestartPolicy: firstNonEmpty(parsed.flags["restart"], "Always")}
	k.Pods = append(k.Pods, &K8sPod{NS: namespace, Name: name, Labels: template.Labels, T: template, Created: k.now(), IP: k.podIP()})

	return result{out: "pod/" + name + " created\n"}
}

// ---- rollouts ---------------------------------------------------------------------------------------------------

func (k *K8sState) cmdRollout(parsed *kubeArgs) result {
	if len(parsed.words) < 2 {
		return result{out: "error: required subcommand and resource not specified\n", status: 1}
	}
	action := parsed.words[0]
	deployment, problem := k.deploymentFrom(parsed, 1)
	if problem != "" {
		return result{out: problem + "\n", status: 1}
	}
	switch action {
	case "status":
		out := strings.Builder{}
		for waited := 0; waited < 40; waited++ {
			ready, updated := k.deploymentCounts(deployment)
			total := len(k.podsOf(deployment))
			switch {
			case updated < deployment.Replicas:
				out.WriteString(fmt.Sprintf("Waiting for deployment \"%s\" rollout to finish: %d out of %d new replicas have been updated...\n", deployment.Name, updated, deployment.Replicas))
			case total > updated:
				out.WriteString(fmt.Sprintf("Waiting for deployment \"%s\" rollout to finish: %d old replicas are pending termination...\n", deployment.Name, total-updated))
			case ready < deployment.Replicas:
				out.WriteString(fmt.Sprintf("Waiting for deployment \"%s\" rollout to finish: %d of %d updated replicas are available...\n", deployment.Name, ready, deployment.Replicas))
			default:
				out.WriteString(fmt.Sprintf("deployment \"%s\" successfully rolled out\n", deployment.Name))

				return result{out: lastLines(out.String(), 3)}
			}
			k.machine.Advance(5 * time.Second)
		}

		return result{out: lastLines(out.String(), 2) + "error: timed out waiting for the condition\n", status: 1}
	case "history":
		revisions := append([]K8sRevision{}, deployment.Revisions...)
		sort.Slice(revisions, func(left int, right int) bool { return revisions[left].N < revisions[right].N })
		rows := [][]string{{"REVISION", "CHANGE-CAUSE"}}
		for _, revision := range revisions {
			rows = append(rows, []string{strconv.Itoa(revision.N), "<none>"})
		}

		return result{out: fmt.Sprintf("deployment.apps/%s \n%s", deployment.Name, table(rows))}
	case "undo":
		target := -1
		if wanted := atoi(parsed.flags["to-revision"]); wanted > 0 {
			for index, revision := range deployment.Revisions {
				if revision.N == wanted {
					target = index
				}
			}
			if target < 0 {
				return result{out: fmt.Sprintf("error: unable to find specified revision %d in history\n", wanted), status: 1}
			}
		} else {
			best := -1
			for index, revision := range deployment.Revisions {
				if index != deployment.Current && revision.N > best {
					best, target = revision.N, index
				}
			}
			if target < 0 {
				return result{out: fmt.Sprintf("error: no rollout history found for deployment \"%s\"\n", deployment.Name), status: 1}
			}
		}
		deployment.Current = target
		deployment.Revisions[target].N = deployment.nextRevision()
		deployment.Revisions[target].At = k.now()
		deployment.Generation++
		k.reconcile(deployment)

		return result{out: "deployment.apps/" + deployment.Name + " rolled back\n"}
	case "restart":
		k.changeTemplate(deployment, func(template *K8sTemplate) { template.Annotation = k.now().Format(time.RFC3339) })

		return result{out: "deployment.apps/" + deployment.Name + " restarted\n"}
	}

	return result{out: fmt.Sprintf("error: unknown rollout command \"%s\"\n", action), status: 1}
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}

	return strings.Join(lines, "\n") + "\n"
}

// ---- exec -------------------------------------------------------------------------------------------------------

func (k *K8sState) cmdExec(parsed *kubeArgs, raw []string) result {
	if len(parsed.words) < 1 {
		return result{out: "error: expected 'exec (POD | TYPE/NAME) COMMAND [ARG1] [ARG2] ... [ARGN]'.\n", status: 1}
	}
	pod := k.findPod(parsed.ns(k), parsed.words[0])
	if pod == nil {
		return result{out: fmt.Sprintf("Error from server (NotFound): pods \"%s\" not found\n", parsed.words[0]), status: 1}
	}
	view := k.podView(pod)
	if view.Phase != "Running" || view.Status != "Running" && view.Status != "CrashLoopBackOff" {
		return result{out: fmt.Sprintf("error: unable to upgrade connection: container not found (\"app\")\n"), status: 1}
	}
	command := []string{}
	seen := false
	for _, word := range parsed.words[1:] {
		if word == "--" {
			seen = true
			continue
		}
		command = append(command, word)
	}
	if !seen {
		command = parsed.words[1:]
	}
	if len(command) == 0 {
		return result{out: "error: you must specify at least one command for the container\n", status: 1}
	}
	switch command[0] {
	case "env", "printenv":
		keys := []string{}
		for key := range view.Env {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := strings.Builder{}
		out.WriteString("HOSTNAME=" + pod.Name + "\n")
		for _, key := range keys {
			out.WriteString(key + "=" + view.Env[key] + "\n")
		}

		return result{out: out.String()}
	case "hostname":
		return result{out: pod.Name + "\n"}
	case "cat":
		if len(command) > 1 {
			if image := k.Images[normalizeRef(pod.T.Image)]; image != nil {
				if content, found := image.Files[command[1]]; found {
					return result{out: strings.TrimSuffix(content, "\n") + "\n"}
				}
			}

			return result{out: fmt.Sprintf("cat: %s: No such file or directory\ncommand terminated with exit code 1\n", command[1]), status: 1}
		}
	case "curl", "wget":
		return k.curlFromPod(pod, command[len(command)-1])
	}

	return result{out: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: \"%s\": executable file not found in $PATH: unknown\ncommand terminated with exit code 126\n", command[0]), status: 126}
}

// curlFromPod resolves a service name the way cluster DNS does and follows the service to a ready pod.
func (k *K8sState) curlFromPod(pod *K8sPod, target string) result {
	match := urlPattern.FindStringSubmatch(target)
	if match == nil {
		return result{status: 2}
	}
	host := match[1]
	port := 80
	if match[2] != "" {
		port = atoi(match[2])
	}
	name, namespace := host, pod.NS
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		name, namespace = parts[0], parts[1]
	}
	for _, service := range k.Services {
		if service.NS != namespace || service.Name != name {
			continue
		}
		for _, servicePort := range service.Ports {
			if servicePort.Port != port {
				continue
			}
			ready, _ := k.endpointsOf(service)
			if len(ready) == 0 {
				return result{out: fmt.Sprintf("curl: (7) Failed to connect to %s port %d after 3 ms: Couldn't connect to server\n", host, port), status: 7}
			}
			view := k.podView(ready[0])
			if view.Listens != servicePort.TargetPort {
				return result{out: "curl: (56) Recv failure: Connection reset by peer\n", status: 56}
			}

			return result{out: view.Banner + "\n"}
		}

		return result{out: fmt.Sprintf("curl: (7) Failed to connect to %s port %d after 3 ms: Couldn't connect to server\n", host, port), status: 7}
	}

	return result{out: fmt.Sprintf("curl: (6) Could not resolve host: %s\n", host), status: 6}
}
