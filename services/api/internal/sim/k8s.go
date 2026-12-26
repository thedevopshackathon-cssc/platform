package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// The Kubernetes engine of the simulator: one node, deployments that roll out pod by pod, services and endpoints, config maps, events.
// A pod's state is worked out from its template and its age, so it evolves as the virtual clock moves: ImagePullBackOff, CrashLoopBackOff,
// Pending, OOMKilled, readiness failures and healthy pods are all consequences of what the manifest says. Container programs are described
// by the same "# sim:" lines as Docker images (needs_env, listens, health_path, mem_mb, oom_after ...).

// K8sTemplate is a pod template.
type K8sTemplate struct {
	Labels        map[string]string
	Image         string
	Command       []string
	Env           map[string]string
	EnvFrom       []string
	KeyRefs       []K8sKeyRef
	ReqMemMB      int
	ReqCPU        int
	LimMemMB      int
	LimCPU        int
	ProbePath     string
	ProbePort     int
	HasProbe      bool
	NodeSelector  map[string]string
	RestartPolicy string
	Annotation    string
}

// K8sKeyRef is an environment variable taken from one key of a config map.
type K8sKeyRef struct {
	Var    string
	Config string
	Key    string
}

// K8sRevision is one version of a deployment's template.
type K8sRevision struct {
	N        int
	Hash     string
	Template K8sTemplate
	At       time.Time
}

// K8sDeployment is a deployment with its history.
type K8sDeployment struct {
	NS         string
	Name       string
	Replicas   int
	Selector   map[string]string
	Revisions  []K8sRevision
	Current    int // index into Revisions
	Created    time.Time
	Generation int
	SpecHash   string
}

// K8sPod is one pod.
type K8sPod struct {
	NS      string
	Name    string
	Labels  map[string]string
	T       K8sTemplate
	Owner   string // deployment name, empty for a bare pod
	RSHash  string
	Created time.Time
	IP      string
	Hash    string
	// Env is what the container was started with. Config maps are read when it starts, so a later change does not reach a running pod.
	Env    map[string]string
	Frozen bool
}

// K8sPort is one port of a service.
type K8sPort struct {
	Name       string
	Port       int
	TargetPort int
	NodePort   int
}

// K8sService is a service.
type K8sService struct {
	NS       string
	Name     string
	Type     string
	Selector map[string]string
	Ports    []K8sPort
	Headless bool
	Created  time.Time
	IP       string
	Hash     string
}

// K8sConfigMap is a config map.
type K8sConfigMap struct {
	NS      string
	Name    string
	Data    map[string]string
	Created time.Time
	Hash    string
}

// K8sState is the cluster.
type K8sState struct {
	Images      map[string]*DockerImage
	Namespaces  map[string]time.Time
	Deployments []*K8sDeployment
	Pods        []*K8sPod
	Services    []*K8sService
	ConfigMaps  []*K8sConfigMap
	NodeMemMB   int
	NodeCPU     int
	Context     string
	CurrentNS   string
	Baseline    map[string]string // kind/ns/name to the hash at the start, for "left alone" checks
	counter     int
	machine     *Machine
	clock       func() time.Time
}

func newK8sState(machine *Machine) *K8sState {
	return &K8sState{
		Images:     map[string]*DockerImage{},
		Namespaces: map[string]time.Time{"default": machine.Now.Add(-30 * 24 * time.Hour), "kube-system": machine.Now.Add(-30 * 24 * time.Hour)},
		NodeMemMB:  1536, NodeCPU: 2000, Context: "gotham-lab", CurrentNS: "default",
		Baseline: map[string]string{}, machine: machine,
	}
}

func (k *K8sState) now() time.Time {
	if k.clock != nil {
		return k.clock()
	}

	return k.machine.Now
}

func (k *K8sState) token(word string, length int) string {
	k.counter++
	sum := hash(fmt.Sprintf("%s|%d|%d", word, k.counter, k.machine.Seed))

	return sum[:length]
}

// ---- reading manifests ------------------------------------------------------------------------------------------

func dig(value any, path ...string) any {
	for _, key := range path {
		node, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = node[key]
	}

	return value
}

func asString(value any) string {
	if value == nil {
		return ""
	}

	return fmt.Sprint(value)
}

func stringMap(value any) map[string]string {
	out := map[string]string{}
	if node, ok := value.(map[string]any); ok {
		for key, item := range node {
			out[key] = asString(item)
		}
	}

	return out
}

// quantityMB reads 256Mi, 1Gi, 128M or plain bytes as megabytes.
func quantityMB(text string) int {
	match := regexp.MustCompile(`^(\d+(?:\.\d+)?)([A-Za-z]*)$`).FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return 0
	}
	number, _ := strconv.ParseFloat(match[1], 64)
	switch match[2] {
	case "Gi", "G":
		return int(number * 1024)
	case "Mi", "M", "":
		if match[2] == "" {
			return int(number / (1024 * 1024))
		}

		return int(number)
	case "Ki", "K":
		return int(number / 1024)
	}

	return int(number)
}

func quantityCPU(text string) int {
	text = strings.TrimSpace(text)
	if strings.HasSuffix(text, "m") {
		return atoi(strings.TrimSuffix(text, "m"))
	}
	number, _ := strconv.ParseFloat(text, 64)

	return int(number * 1000)
}

// templateOf reads the first container of a pod spec.
func templateOf(podSpec any, labels map[string]string) K8sTemplate {
	template := K8sTemplate{Labels: labels, Env: map[string]string{}, NodeSelector: stringMap(dig(podSpec, "nodeSelector")), RestartPolicy: asString(dig(podSpec, "restartPolicy"))}
	containers, _ := dig(podSpec, "containers").([]any)
	if len(containers) == 0 {
		return template
	}
	container := containers[0]
	template.Image = asString(dig(container, "image"))
	for _, word := range toList(dig(container, "command")) {
		template.Command = append(template.Command, word)
	}
	for _, word := range toList(dig(container, "args")) {
		template.Command = append(template.Command, word)
	}
	if env, ok := dig(container, "env").([]any); ok {
		for _, item := range env {
			name := asString(dig(item, "name"))
			if ref := dig(item, "valueFrom", "configMapKeyRef"); ref != nil {
				template.KeyRefs = append(template.KeyRefs, K8sKeyRef{Var: name, Config: asString(dig(ref, "name")), Key: asString(dig(ref, "key"))})
			} else {
				template.Env[name] = asString(dig(item, "value"))
			}
		}
	}
	if from, ok := dig(container, "envFrom").([]any); ok {
		for _, item := range from {
			if name := asString(dig(item, "configMapRef", "name")); name != "" {
				template.EnvFrom = append(template.EnvFrom, name)
			}
		}
	}
	template.ReqMemMB = quantityMB(asString(dig(container, "resources", "requests", "memory")))
	template.ReqCPU = quantityCPU(asString(dig(container, "resources", "requests", "cpu")))
	template.LimMemMB = quantityMB(asString(dig(container, "resources", "limits", "memory")))
	template.LimCPU = quantityCPU(asString(dig(container, "resources", "limits", "cpu")))
	if probe := dig(container, "readinessProbe"); probe != nil {
		template.HasProbe = true
		template.ProbePath = asString(dig(probe, "httpGet", "path"))
		template.ProbePort = atoi(asString(dig(probe, "httpGet", "port")))
	}

	return template
}

func toList(value any) []string {
	out := []string{}
	if list, ok := value.([]any); ok {
		for _, item := range list {
			out = append(out, asString(item))
		}
	}

	return out
}

func (template K8sTemplate) hash() string {
	encoded, _ := json.Marshal(template)

	return hash(string(encoded))
}

// ---- applying manifests -----------------------------------------------------------------------------------------

// apply reads a (multi document) manifest and creates or updates what it describes. The lines it returns are kubectl's.
func (k *K8sState) apply(text string, namespace string) ([]string, string) {
	decoder := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	lines := []string{}
	for {
		var document map[string]any
		err := decoder.Decode(&document)
		if err == io.EOF {
			break
		}
		if err != nil {
			return lines, "error: error parsing: " + strings.TrimPrefix(err.Error(), "yaml: ")
		}
		if document == nil {
			continue
		}
		line, problem := k.applyOne(document, namespace)
		if problem != "" {
			return lines, problem
		}
		lines = append(lines, line)
	}

	return lines, ""
}

func specHash(document map[string]any) string {
	encoded, _ := json.Marshal(map[string]any{"spec": document["spec"], "data": document["data"]})

	return hash(string(encoded))
}

func (k *K8sState) applyOne(document map[string]any, defaultNS string) (string, string) {
	kind := asString(document["kind"])
	name := asString(dig(document, "metadata", "name"))
	namespace := firstNonEmpty(asString(dig(document, "metadata", "namespace")), defaultNS)
	if kind == "" {
		return "", "error: error validating data: kind not set"
	}
	if name == "" && kind != "List" {
		return "", fmt.Sprintf("error: error validating data: missing metadata.name in %s", kind)
	}
	if kind != "Namespace" {
		if _, found := k.Namespaces[namespace]; !found {
			return "", fmt.Sprintf("Error from server (NotFound): error when creating \"%s\": namespaces \"%s\" not found", name, namespace)
		}
	}
	changeHash := specHash(document)
	verb := "created"
	switch kind {
	case "Namespace":
		if _, found := k.Namespaces[name]; found {
			return "namespace/" + name + " unchanged", ""
		}
		k.Namespaces[name] = k.now()

		return "namespace/" + name + " created", ""
	case "ConfigMap":
		data := stringMap(document["data"])
		for _, existing := range k.ConfigMaps {
			if existing.NS == namespace && existing.Name == name {
				if existing.Hash == changeHash {
					return "configmap/" + name + " unchanged", ""
				}
				existing.Data, existing.Hash = data, changeHash

				return "configmap/" + name + " configured", ""
			}
		}
		k.ConfigMaps = append(k.ConfigMaps, &K8sConfigMap{NS: namespace, Name: name, Data: data, Created: k.now(), Hash: changeHash})

		return "configmap/" + name + " created", ""
	case "Service":
		return k.applyService(document, name, namespace, changeHash)
	case "Deployment":
		return k.applyDeployment(document, name, namespace, changeHash)
	case "Pod":
		for _, existing := range k.Pods {
			if existing.NS == namespace && existing.Name == name {
				return "pod/" + name + " unchanged", ""
			}
		}
		labels := stringMap(dig(document, "metadata", "labels"))
		template := templateOf(document["spec"], labels)
		k.Pods = append(k.Pods, &K8sPod{NS: namespace, Name: name, Labels: labels, T: template, Created: k.now(), IP: k.podIP(), Hash: changeHash})

		return "pod/" + name + " created", ""
	}
	_ = verb

	return "", fmt.Sprintf("error: unable to recognize \"manifest\": no matches for kind \"%s\" in this lab cluster", kind)
}

func (k *K8sState) podIP() string {
	k.counter++

	return fmt.Sprintf("10.244.0.%d", 4+k.counter%240)
}

func (k *K8sState) applyService(document map[string]any, name string, namespace string, changeHash string) (string, string) {
	spec := document["spec"]
	service := &K8sService{NS: namespace, Name: name, Type: firstNonEmpty(asString(dig(spec, "type")), "ClusterIP"), Selector: stringMap(dig(spec, "selector")), Created: k.now(), Hash: changeHash, Headless: asString(dig(spec, "clusterIP")) == "None"}
	if ports, ok := dig(spec, "ports").([]any); ok {
		for _, item := range ports {
			port := K8sPort{Name: asString(dig(item, "name")), Port: atoi(asString(dig(item, "port"))), NodePort: atoi(asString(dig(item, "nodePort")))}
			port.TargetPort = atoi(asString(dig(item, "targetPort")))
			if port.TargetPort == 0 {
				port.TargetPort = port.Port
			}
			service.Ports = append(service.Ports, port)
		}
	}
	if !service.Headless {
		service.IP = fmt.Sprintf("10.96.%d.%d", 10+len(k.Services), 20+k.counter%200)
	}
	for index, existing := range k.Services {
		if existing.NS == namespace && existing.Name == name {
			if existing.Hash == changeHash {
				return "service/" + name + " unchanged", ""
			}
			service.IP, service.Created = existing.IP, existing.Created
			k.Services[index] = service

			return "service/" + name + " configured", ""
		}
	}
	k.Services = append(k.Services, service)

	return "service/" + name + " created", ""
}

func (k *K8sState) applyDeployment(document map[string]any, name string, namespace string, changeHash string) (string, string) {
	spec := document["spec"]
	labels := stringMap(dig(spec, "template", "metadata", "labels"))
	selector := stringMap(dig(spec, "selector", "matchLabels"))
	template := templateOf(dig(spec, "template", "spec"), labels)
	replicas := 1
	if value := dig(spec, "replicas"); value != nil {
		replicas = atoi(asString(value))
	}
	for key, value := range selector {
		if labels[key] != value {
			return "", fmt.Sprintf("The Deployment \"%s\" is invalid: spec.template.metadata.labels: Invalid value: map[string]string{...}: `selector` does not match template `labels`", name)
		}
	}
	for _, existing := range k.Deployments {
		if existing.NS != namespace || existing.Name != name {
			continue
		}
		if existing.SpecHash == changeHash {
			return "deployment.apps/" + name + " unchanged", ""
		}
		existing.SpecHash = changeHash
		existing.Replicas = replicas
		existing.Generation++
		existing.setTemplate(template, k.now())
		k.reconcile(existing)

		return "deployment.apps/" + name + " configured", ""
	}
	deployment := &K8sDeployment{NS: namespace, Name: name, Replicas: replicas, Selector: selector, Created: k.now(), Generation: 1, SpecHash: changeHash}
	deployment.setTemplate(template, k.now())
	k.Deployments = append(k.Deployments, deployment)
	k.reconcile(deployment)

	return "deployment.apps/" + name + " created", ""
}

// setTemplate makes the template current. A template seen before brings back its old revision, as an undo does.
func (deployment *K8sDeployment) setTemplate(template K8sTemplate, at time.Time) {
	hashNow := template.hash()
	for index, revision := range deployment.Revisions {
		if revision.Hash == hashNow {
			deployment.Current = index
			deployment.Revisions[index].N = deployment.nextRevision()
			deployment.Revisions[index].At = at

			return
		}
	}
	deployment.Revisions = append(deployment.Revisions, K8sRevision{N: deployment.nextRevision(), Hash: hashNow, Template: template, At: at})
	deployment.Current = len(deployment.Revisions) - 1
}

func (deployment *K8sDeployment) nextRevision() int {
	highest := 0
	for _, revision := range deployment.Revisions {
		highest = max(highest, revision.N)
	}

	return highest + 1
}

func (deployment *K8sDeployment) template() K8sTemplate {
	return deployment.Revisions[deployment.Current].Template
}

// ---- the deployment controller ----------------------------------------------------------------------------------

func (k *K8sState) podsOf(deployment *K8sDeployment) []*K8sPod {
	list := []*K8sPod{}
	for _, pod := range k.Pods {
		if pod.Owner == deployment.Name && pod.NS == deployment.NS {
			list = append(list, pod)
		}
	}

	return list
}

func (k *K8sState) removePod(target *K8sPod) {
	kept := k.Pods[:0]
	for _, pod := range k.Pods {
		if pod != target {
			kept = append(kept, pod)
		}
	}
	k.Pods = kept
}

// reconcile moves a deployment one step towards its desired state: surge new pods, retire old ones once enough new ones are ready.
func (k *K8sState) reconcile(deployment *K8sDeployment) {
	current := deployment.Revisions[deployment.Current]
	all := k.podsOf(deployment)
	fresh, old := []*K8sPod{}, []*K8sPod{}
	for _, pod := range all {
		if pod.RSHash == current.Hash {
			fresh = append(fresh, pod)
		} else {
			old = append(old, pod)
		}
	}
	surge := max(1, int(math.Ceil(float64(deployment.Replicas)/4)))
	unavailable := deployment.Replicas / 4
	ready := 0
	for _, pod := range all {
		if k.podView(pod).Ready {
			ready++
		}
	}

	// Retire an old pod when taking it away still leaves enough ready pods. Pods that are not ready go first.
	sort.SliceStable(old, func(left int, right int) bool { return !k.podView(old[left]).Ready && k.podView(old[right]).Ready })
	// Old pods that are not ready anyway go as soon as their replacement exists, as in the real controller.
	for len(old) > 0 && (len(all) > deployment.Replicas+surge || !k.podView(old[0]).Ready && len(fresh) > 0 || ready-btoi(k.podView(old[0]).Ready) >= deployment.Replicas-unavailable && k.freshReady(fresh) > 0) {
		if k.podView(old[0]).Ready {
			ready--
		}
		k.removePod(old[0])
		all = k.podsOf(deployment)
		old = old[1:]
		if len(fresh) >= deployment.Replicas {
			break
		}
	}
	// A deployment with fewer replicas than pods drops the extra pods.
	for len(fresh) > deployment.Replicas {
		k.removePod(fresh[len(fresh)-1])
		fresh = fresh[:len(fresh)-1]
	}
	// Create new pods while there is room.
	all = k.podsOf(deployment)
	for len(fresh) < deployment.Replicas && len(all) < deployment.Replicas+surge {
		pod := &K8sPod{NS: deployment.NS, Name: fmt.Sprintf("%s-%s-%s", deployment.Name, current.Hash[:9], k.token(deployment.Name, 5)), Labels: current.Template.Labels, T: current.Template, Owner: deployment.Name, RSHash: current.Hash, Created: k.now(), IP: k.podIP()}
		k.Pods = append(k.Pods, pod)
		fresh = append(fresh, pod)
		all = append(all, pod)
	}
}

func (k *K8sState) freshReady(pods []*K8sPod) int {
	count := 0
	for _, pod := range pods {
		if k.podView(pod).Ready {
			count++
		}
	}

	return count
}

// tick runs the controllers once. It is called every virtual second.
func (k *K8sState) tick() {
	for _, deployment := range k.Deployments {
		k.reconcile(deployment)
	}
}

// ---- pod state --------------------------------------------------------------------------------------------------

// PodView is what kubectl shows about a pod.
type PodView struct {
	Phase      string
	Status     string
	Ready      bool
	Restarts   int
	LastReason string
	LastExit   int
	Logs       []string
	Previous   []string
	Message    string
	Events     []K8sEvent
	Listens    int
	Banner     string
	HealthPath string
	Env        map[string]string
	Age        time.Duration
	// RestartAgo is how long since the last restart, for the (3m ago) text.
	RestartAgo time.Duration
}

// K8sEvent is one line of the events table.
type K8sEvent struct {
	Type    string
	Reason  string
	Age     time.Duration
	From    string
	Message string
}

// requestedByOthers is the memory already promised to the other scheduled pods.
func (k *K8sState) scheduledMemory(except *K8sPod) int {
	total := 0
	for _, pod := range k.Pods {
		if pod != except && k.fits(pod) {
			total += pod.T.ReqMemMB
		}
	}

	return total
}

// fits says whether the node can take the pod, ignoring the pods that cannot be scheduled themselves.
func (k *K8sState) fits(pod *K8sPod) bool {
	for key, value := range pod.T.NodeSelector {
		if key != "kubernetes.io/hostname" || value != "gotham-node" {
			return false
		}
	}

	return pod.T.ReqMemMB <= k.NodeMemMB && pod.T.ReqCPU <= k.NodeCPU
}

func (k *K8sState) unschedulable(pod *K8sPod) string {
	for key := range pod.T.NodeSelector {
		return fmt.Sprintf("0/1 nodes are available: 1 node(s) didn't match Pod's node affinity/selector (%s).", key)
	}
	used := 0
	for _, other := range k.Pods {
		if other != pod && k.fits(other) && other.Created.Before(pod.Created) || other != pod && k.fits(other) && other.Created.Equal(pod.Created) && other.Name < pod.Name {
			used += other.T.ReqMemMB
		}
	}
	if pod.T.ReqMemMB > k.NodeMemMB-used {
		return "0/1 nodes are available: 1 Insufficient memory. preemption: 0/1 nodes are available: 1 No preemption victims found for incoming pod."
	}
	if pod.T.ReqCPU > k.NodeCPU {
		return "0/1 nodes are available: 1 Insufficient cpu. preemption: 0/1 nodes are available: 1 No preemption victims found for incoming pod."
	}

	return ""
}

func (k *K8sState) configMap(namespace string, name string) *K8sConfigMap {
	for _, config := range k.ConfigMaps {
		if config.NS == namespace && config.Name == name {
			return config
		}
	}

	return nil
}

// podView works out the state of a pod from its template, the cluster and its age.
func (k *K8sState) podView(pod *K8sPod) PodView {
	age := k.now().Sub(pod.Created)
	seconds := int(age.Seconds())
	view := PodView{Phase: "Pending", Status: "Pending", Age: age, Env: map[string]string{}}
	name := pod.Name
	scheduler := "default-scheduler"
	view.Events = append(view.Events, K8sEvent{Type: "Normal", Reason: "Scheduled", Age: age, From: scheduler, Message: fmt.Sprintf("Successfully assigned %s/%s to gotham-node", pod.NS, name)})

	// Can it be placed on the node?
	if reason := k.unschedulable(pod); reason != "" {
		view.Events = []K8sEvent{{Type: "Warning", Reason: "FailedScheduling", Age: age, From: scheduler, Message: reason}}
		view.Message = reason

		return view
	}

	// Is the image there?
	image := k.Images[normalizeRef(pod.T.Image)]
	view.Events = append(view.Events, K8sEvent{Type: "Normal", Reason: "Pulling", Age: age, From: "kubelet", Message: fmt.Sprintf("Pulling image \"%s\"", pod.T.Image)})
	if image == nil {
		view.Status = "ErrImagePull"
		if seconds >= 4 {
			view.Status = "ImagePullBackOff"
		}
		repo := normalizeRef(pod.T.Image)
		registry := "docker.io/library/" + repo
		if strings.Contains(repo, "/") {
			registry = "docker.io/" + repo
		}
		failure := fmt.Sprintf("Failed to pull image \"%s\": rpc error: code = NotFound desc = failed to pull and unpack image \"%s\": failed to resolve reference \"%s\": %s: not found", pod.T.Image, registry, registry, registry)
		view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: failure}, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: "Error: ErrImagePull"}, K8sEvent{Type: "Normal", Reason: "BackOff", Age: age, From: "kubelet", Message: fmt.Sprintf("Back-off pulling image \"%s\"", pod.T.Image)}, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: "Error: ImagePullBackOff"})
		view.Message = failure

		return view
	}

	// Settings from config maps. A running pod keeps what it read when it started.
	for key, value := range image.Env {
		view.Env[key] = value
	}
	for key, value := range pod.T.Env {
		view.Env[key] = value
	}
	if pod.Frozen {
		for key, value := range pod.Env {
			view.Env[key] = value
		}
	}
	for _, name := range pod.T.EnvFrom {
		if pod.Frozen {
			break
		}
		config := k.configMap(pod.NS, name)
		if config == nil {
			view.Status = "CreateContainerConfigError"
			message := fmt.Sprintf("configmap \"%s\" not found", name)
			view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: "Error: " + message})
			view.Message = message

			return view
		}
		for key, value := range config.Data {
			view.Env[key] = value
		}
	}
	for _, ref := range pod.T.KeyRefs {
		if pod.Frozen {
			break
		}
		config := k.configMap(pod.NS, ref.Config)
		if config == nil {
			view.Status = "CreateContainerConfigError"
			message := fmt.Sprintf("configmap \"%s\" not found", ref.Config)
			view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: "Error: " + message})
			view.Message = message

			return view
		}
		value, found := config.Data[ref.Key]
		if !found {
			view.Status = "CreateContainerConfigError"
			message := fmt.Sprintf("couldn't find key %s in ConfigMap %s/%s", ref.Key, pod.NS, ref.Config)
			view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Failed", Age: age, From: "kubelet", Message: "Error: " + message})
			view.Message = message

			return view
		}
		view.Env[ref.Var] = value
	}
	if !pod.Frozen {
		pod.Env = copyMap(view.Env)
		pod.Frozen = true
	}
	view.Events = append(view.Events, K8sEvent{Type: "Normal", Reason: "Pulled", Age: age, From: "kubelet", Message: fmt.Sprintf("Successfully pulled image \"%s\" in 1.2s", pod.T.Image)}, K8sEvent{Type: "Normal", Reason: "Created", Age: age, From: "kubelet", Message: "Created container app"}, K8sEvent{Type: "Normal", Reason: "Started", Age: age, From: "kubelet", Message: "Started container app"})

	// What the program does.
	command := pod.T.Command
	if len(command) == 0 {
		command = append(append([]string{}, image.Entry...), image.Cmd...)
	}
	keys := map[string]string{}
	exit := 0
	logs := []string{}
	if len(command) > 0 {
		if builtin, ok := builtinProgram(command); ok {
			keys = builtin
		} else if _, content, found := (*DockerState)(nil).findProgram(image, command, firstNonEmpty(image.WorkDir, "/")); found {
			keys = programOf(content)
		} else {
			exit = 127
			logs = append(logs, fmt.Sprintf("exec: \"%s\": executable file not found in $PATH", command[0]))
		}
	}
	for _, name := range strings.Split(keys["needs_env"], ",") {
		name = strings.TrimSpace(name)
		if exit == 0 && name != "" && view.Env[name] == "" {
			message := firstNonEmpty(keys["needs_msg"], "Error: environment variable %s is not set")
			logs = append(logs, fmt.Sprintf(message, name))
			exit = 1
		}
	}
	memory := atoi(keys["mem_mb"])
	oomAfter := atoi(keys["oom_after"])
	if exit == 0 && memory > 0 && pod.T.LimMemMB > 0 && pod.T.LimMemMB < memory && oomAfter == 0 {
		exit = 137
		view.LastReason = "OOMKilled"
	}

	view.Logs = splitLog(keys["log"])
	if keys["oneshot"] != "" && pod.T.RestartPolicy == "Never" {
		if seconds < 3 {
			view.Status = "ContainerCreating"
			return view
		}
		view.Phase, view.Status = "Succeeded", "Completed"
		view.Logs = []string{"done"}

		// An echo prints its words, so that is what its log shows.
		if command[0] == "echo" {
			view.Logs = []string{strings.Join(command[1:], " ")}
		}

		return view
	}
	if exit != 0 {
		view.Previous = append(logs, view.Logs...)
		view.Logs = view.Previous
		view.LastExit = exit
		if view.LastReason == "" {
			view.LastReason = "Error"
		}
		switch {
		case seconds < 4:
			view.Status = "ContainerCreating"
		case seconds < 10:
			view.Status, view.Phase = "Error", "Running"
			view.Restarts = 1
		default:
			view.Status, view.Phase = "CrashLoopBackOff", "Running"
			count, since := crashRestarts(seconds - 10)
			view.Restarts = 1 + count
			view.RestartAgo = time.Duration(since) * time.Second
		}
		view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "BackOff", Age: age, From: "kubelet", Message: fmt.Sprintf("Back-off restarting failed container app in pod %s_%s", pod.Name, pod.NS)})
		view.Message = strings.Join(logs, "; ")

		return view
	}
	readyAfter := atoi(keys["ready_after"]) + 3
	if seconds < readyAfter-atoi(keys["ready_after"]) {
		view.Status = "ContainerCreating"
		return view
	}
	view.Phase, view.Status = "Running", "Running"
	view.Listens, view.HealthPath = atoi(keys["listens"]), keys["health_path"]
	view.Banner = renderBanner(keys["banner"], view.Env)
	if from := keys["banner_env"]; from != "" {
		view.Banner = view.Env[from]
	}
	if oomAfter > 0 && memory > 0 && pod.T.LimMemMB > 0 && pod.T.LimMemMB < memory {
		cycle := oomAfter + 5
		view.Restarts = seconds / cycle
		view.RestartAgo = time.Duration(seconds%cycle) * time.Second
		if view.Restarts > 0 {
			view.LastReason, view.LastExit = "OOMKilled", 137
		}
	}
	view.Ready = seconds >= readyAfter
	// The readiness probe must ask for a path and port the program serves.
	if pod.T.HasProbe && view.Ready {
		port := pod.T.ProbePort
		switch {
		case port != view.Listens:
			view.Ready = false
			view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Unhealthy", Age: age, From: "kubelet", Message: fmt.Sprintf("Readiness probe failed: Get \"http://%s:%d%s\": dial tcp %s:%d: connect: connection refused", pod.IP, port, pod.T.ProbePath, pod.IP, port)})
		case view.HealthPath != "" && pod.T.ProbePath != view.HealthPath:
			view.Ready = false
			view.Events = append(view.Events, K8sEvent{Type: "Warning", Reason: "Unhealthy", Age: age, From: "kubelet", Message: "Readiness probe failed: HTTP probe failed with statuscode: 404"})
		}
	}

	return view
}

// crashRestarts counts the restarts of a crashing container after the first one: the wait between them doubles from 10 seconds up to
// 5 minutes, as the kubelet does. It also returns how many seconds ago the last restart was.
func crashRestarts(seconds int) (int, int) {
	delay, total, count, last := 10, 0, 0, 0
	for total+delay <= seconds {
		total += delay
		count++
		last = total
		delay = min(delay*2, 300)
	}

	return count, seconds - last
}

func splitLog(text string) []string {
	out := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\\n", "\n"), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}

	return out
}

// renderBanner fills $NAME in a banner with the pod's settings.
func renderBanner(text string, env map[string]string) string {
	return regexp.MustCompile(`\$([A-Z_]+)`).ReplaceAllStringFunc(strings.ReplaceAll(text, "\\n", "\n"), func(match string) string {
		return env[strings.TrimPrefix(match, "$")]
	})
}

// ---- services and endpoints ---------------------------------------------------------------------------------------

func matches(selector map[string]string, labels map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for key, value := range selector {
		if labels[key] != value {
			return false
		}
	}

	return true
}

// endpointsOf lists the ready and not ready pod addresses behind a service.
func (k *K8sState) endpointsOf(service *K8sService) (ready []*K8sPod, notReady []*K8sPod) {
	for _, pod := range k.Pods {
		if pod.NS != service.NS || !matches(service.Selector, pod.Labels) {
			continue
		}
		view := k.podView(pod)
		if view.Phase != "Running" {
			continue
		}
		if view.Ready {
			ready = append(ready, pod)
		} else {
			notReady = append(notReady, pod)
		}
	}

	return ready, notReady
}

// serveNodePort answers a request to a node port: through the service, to a ready pod, on the service's target port.
func (k *K8sState) serveNodePort(port int) (httpResult, bool) {
	for _, service := range k.Services {
		for _, servicePort := range service.Ports {
			if servicePort.NodePort != port || service.Type != "NodePort" {
				continue
			}
			ready, _ := k.endpointsOf(service)
			if len(ready) == 0 {
				return httpResult{ConnErr: "Connection refused"}, true
			}
			pod := ready[(port+k.machine.Now.Second())%len(ready)]
			view := k.podView(pod)
			if view.Listens != servicePort.TargetPort {
				return httpResult{ConnErr: "Connection reset by peer"}, true
			}

			return httpResult{Code: 200, Body: view.Banner + "\n"}, true
		}
	}

	return httpResult{}, false
}

// age text such as 5m or 2h, as kubectl prints it.
func shortAge(duration time.Duration) string {
	seconds := int(duration.Seconds())
	switch {
	case seconds < 120:
		return fmt.Sprintf("%ds", max(seconds, 0))
	case seconds < 3600*3:
		return fmt.Sprintf("%dm", seconds/60)
	case seconds < 86400*2:
		return fmt.Sprintf("%dh", seconds/3600)
	}

	return fmt.Sprintf("%dd", seconds/86400)
}
