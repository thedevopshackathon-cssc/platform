package sim

func (docker *DockerState) cmdCompose(c *cmd, args []string) result {
	return result{out: "docker: 'compose' is not a docker command.\nSee 'docker --help'\n", status: 1}
}
