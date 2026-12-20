package sim

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func (k *K8sState) deployment(namespace string, name string) *K8sDeployment {
	for _, deployment := range k.Deployments {
		if deployment.NS == namespace && deployment.Name == name {
			return deployment
		}
	}

	return nil
}

func (k *K8sState) service(namespace string, name string) *K8sService {
	for _, service := range k.Services {
		if service.NS == namespace && service.Name == name {
			return service
		}
	}

	return nil
}

// sortedPods lists the pods of a deployment by name.
func (k *K8sState) sortedPods(deployment *K8sDeployment) []*K8sPod {
	pods := k.podsOf(deployment)
	sort.Slice(pods, func(left int, right int) bool { return pods[left].Name < pods[right].Name })

	return pods
}

// rolloutComplete: every pod belongs to the current revision, all are ready, and there are as many as wanted.
func (k *K8sState) rolloutComplete(deployment *K8sDeployment) bool {
	ready, updated := k.deploymentCounts(deployment)
	total := len(k.podsOf(deployment))

	return deployment.Replicas > 0 && ready == deployment.Replicas && updated == deployment.Replicas && total == deployment.Replicas
}

func (live *liveSession) k8sNames(arguments map[string]any) (string, string) {
	return live.text(arguments["ns"]), live.text(arguments["name"])
}

// k8sLeaf evaluates the Kubernetes checks. handled is false for any other check name.
func (live *liveSession) k8sLeaf(name string, argument any) (bool, bool) {
	if !strings.HasPrefix(name, "k8s_") {
		return false, false
	}
	k := live.machine.K8s
	if k == nil {
		return true, false
	}
	arguments := live.args(argument)
	namespace, objectName := live.k8sNames(arguments)
	deployment := k.deployment(namespace, objectName)

	switch name {
	case "k8s_deployment_available":
		return true, deployment != nil && k.rolloutComplete(deployment)
	case "k8s_deployment_label":
		return true, deployment != nil && deployment.template().Labels[live.text(arguments["key"])] == live.text(arguments["value"])
	case "k8s_deployment_exists":
		return true, deployment != nil
	case "k8s_deployment_image_tag":
		return true, deployment != nil && strings.HasSuffix(deployment.template().Image, ":"+live.text(arguments["tag"]))
	case "k8s_deployment_env":
		if deployment == nil {
			return true, false
		}
		value, set := deployment.template().Env[live.text(arguments["var"])]
		if wanted, given := arguments["value"]; given {
			return true, set && value == live.text(wanted)
		}

		return true, set && value != ""
	case "k8s_memory_request_between", "k8s_memory_limit_between":
		if deployment == nil {
			return true, false
		}
		value := deployment.template().ReqMemMB
		if name == "k8s_memory_limit_between" {
			value = deployment.template().LimMemMB
		}

		return true, value >= asInt(arguments["min"], live.values) && value <= asInt(arguments["max"], live.values)
	case "k8s_no_pod_status":
		for _, pod := range k.Pods {
			if pod.NS == namespace && k.podView(pod).Status == live.text(arguments["status"]) {
				return true, false
			}
		}

		return true, true
	case "k8s_pods_ready":
		if deployment == nil {
			return true, false
		}
		ready, _ := k.deploymentCounts(deployment)

		return true, ready >= asInt(arguments["count"], live.values)
	case "k8s_no_oom":
		if deployment == nil {
			return true, false
		}
		for _, pod := range k.podsOf(deployment) {
			if view := k.podView(pod); view.LastReason == "OOMKilled" || view.Status == "OOMKilled" {
				return true, false
			}
		}

		return true, true
	case "k8s_service_selector":
		service := k.service(namespace, objectName)

		return true, service != nil && service.Selector[live.text(arguments["key"])] == live.text(arguments["value"])
	case "k8s_service_target_port":
		service := k.service(namespace, objectName)

		return true, service != nil && len(service.Ports) > 0 && service.Ports[0].TargetPort == asInt(arguments["port"], live.values)
	case "k8s_endpoints_ready":
		service := k.service(namespace, objectName)
		if service == nil {
			return true, false
		}
		ready, _ := k.endpointsOf(service)

		return true, len(ready) >= asInt(arguments["min"], live.values)
	case "k8s_configmap_value":
		config := k.configMap(namespace, objectName)

		return true, config != nil && config.Data[live.text(arguments["key"])] == live.text(arguments["value"])
	case "k8s_probe_path":
		return true, deployment != nil && deployment.template().HasProbe && deployment.template().ProbePath == live.text(arguments["path"])
	case "k8s_pod_exists":
		for _, pod := range k.Pods {
			if pod.NS == namespace && strings.HasPrefix(pod.Name, live.text(arguments["prefix"])) {
				return true, true
			}
		}

		return true, false
	case "k8s_rollout_complete":
		return true, deployment != nil && k.rolloutComplete(deployment)
	case "k8s_object_unchanged":
		kind := live.text(arguments["kind"])
		want := k.Baseline[kind+"/"+namespace+"/"+objectName]
		switch kind {
		case "deployment":
			return true, deployment != nil && deployment.SpecHash == want
		case "service":
			service := k.service(namespace, objectName)

			return true, service != nil && service.Hash == want
		case "configmap":
			config := k.configMap(namespace, objectName)

			return true, config != nil && config.Hash == want
		}

		return true, false
	}

	return true, false
}

// k8sAnswer computes the answers of Kubernetes questions from the live cluster. The argument is NAMESPACE|NAME|EXTRA.
func (live *liveSession) k8sAnswer(name string, argument string) (string, bool) {
	if !strings.HasPrefix(name, "k8s_") {
		return "", false
	}
	k := live.machine.K8s
	if k == nil {
		return "none", true
	}
	parts := strings.Split(argument, "|")
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	namespace, objectName, extra := parts[0], parts[1], parts[2]
	deployment := k.deployment(namespace, objectName)

	switch name {
	case "k8s_pod_count":
		count := 0
		for _, pod := range k.Pods {
			if pod.NS == namespace {
				count++
			}
		}

		return strconv.Itoa(count), true
	case "k8s_pod_status":
		if deployment != nil {
			if pods := k.sortedPods(deployment); len(pods) > 0 {
				return k.podView(pods[0]).Status, true
			}
		}
		for _, pod := range k.Pods {
			if pod.NS == namespace && pod.Name == objectName {
				return k.podView(pod).Status, true
			}
		}

		return "none", true
	case "k8s_pod_ready":
		if deployment == nil {
			return "none", true
		}
		ready, _ := k.deploymentCounts(deployment)

		return strconv.Itoa(ready) + "/" + strconv.Itoa(deployment.Replicas), true
	case "k8s_new_pods":
		if deployment == nil {
			return "none", true
		}
		_, updated := k.deploymentCounts(deployment)

		return strconv.Itoa(updated), true
	case "k8s_event_match", "k8s_log_match":
		if deployment == nil {
			return "none", true
		}
		expression, err := regexp.Compile(extra)
		if err != nil {
			return "none", true
		}
		for _, pod := range k.sortedPods(deployment) {
			view := k.podView(pod)
			lines := view.Logs
			if name == "k8s_event_match" {
				lines = nil
				for _, event := range view.Events {
					lines = append(lines, event.Message)
				}
			}
			for _, line := range lines {
				if match := expression.FindStringSubmatch(line); match != nil {
					return match[len(match)-1], true
				}
			}
		}

		return "none", true
	case "k8s_new_pod_status":
		if deployment == nil {
			return "none", true
		}
		current := deployment.Revisions[deployment.Current].Hash
		for _, pod := range k.sortedPods(deployment) {
			if pod.RSHash == current {
				return k.podView(pod).Status, true
			}
		}

		return "none", true
	case "k8s_revision_count":
		if deployment == nil {
			return "none", true
		}

		return strconv.Itoa(len(deployment.Revisions)), true
	case "k8s_current_revision":
		if deployment == nil {
			return "none", true
		}

		return strconv.Itoa(deployment.Revisions[deployment.Current].N), true
	case "k8s_last_reason":
		if deployment == nil {
			return "none", true
		}
		for _, pod := range k.sortedPods(deployment) {
			if view := k.podView(pod); view.LastReason != "" {
				return view.LastReason, true
			}
		}

		return "none", true
	case "k8s_memory_limit":
		if deployment == nil || deployment.template().LimMemMB == 0 {
			return "none", true
		}

		return strconv.Itoa(deployment.template().LimMemMB) + "Mi", true
	case "k8s_memory_request":
		if deployment == nil || deployment.template().ReqMemMB == 0 {
			return "none", true
		}

		return strconv.Itoa(deployment.template().ReqMemMB) + "Mi", true
	case "k8s_selector_value":
		if service := k.service(namespace, objectName); service != nil {
			return service.Selector[extra], true
		}

		return "none", true
	case "k8s_label_value":
		if deployment != nil {
			return deployment.template().Labels[extra], true
		}

		return "none", true
	case "k8s_target_port":
		if service := k.service(namespace, objectName); service != nil && len(service.Ports) > 0 {
			return strconv.Itoa(service.Ports[0].TargetPort), true
		}

		return "none", true
	case "k8s_listen_port":
		if deployment != nil {
			if pods := k.sortedPods(deployment); len(pods) > 0 {
				return strconv.Itoa(k.podView(pods[0]).Listens), true
			}
		}

		return "none", true
	case "k8s_endpoints_text":
		if service := k.service(namespace, objectName); service != nil {
			return k.endpointsText(service), true
		}

		return "none", true
	case "k8s_configmap_key_with":
		if config := k.configMap(namespace, objectName); config != nil {
			keys := []string{}
			for key, value := range config.Data {
				if strings.Contains(value, extra) {
					keys = append(keys, key)
				}
			}
			sort.Strings(keys)
			if len(keys) > 0 {
				return keys[0], true
			}
		}

		return "none", true
	}

	return "none", true
}
