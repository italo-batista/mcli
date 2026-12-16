// Command fakecli impersonates docker and kubectl for tests and the quickstart.
// Behaviour depends on the invoked name (argv[0]) and FAKECLI_SCENARIO:
//
//	healthy      all containers/pods running (default)
//	crashloop    a failing container and CrashLoopBackOff/ImagePullBackOff pods
//	daemon_down  every call fails like an unreachable daemon/cluster
//	slow         probes answer after 3 seconds
//
// Interactive helpers: "docker exec -it X sh" reads stdin lines until "exit";
// "docker logs -f X" and "kubectl port-forward ..." stream until interrupted.
package main

import (
	"bufio"
	"embed"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed scenarios
var fixtures embed.FS

func fixture(name string) string {
	b, err := fixtures.ReadFile("scenarios/" + name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func main() {
	tool := filepath.Base(os.Args[0])
	scenario := os.Getenv("FAKECLI_SCENARIO")
	if scenario == "" {
		scenario = "healthy"
	}
	args := strings.Join(os.Args[1:], " ")
	if scenario == "slow" && isProbe(args) {
		time.Sleep(3 * time.Second)
	}
	switch tool {
	case "docker":
		os.Exit(docker(scenario, os.Args[1:], args))
	case "kubectl":
		os.Exit(kubectl(scenario, os.Args[1:], args))
	default:
		_, _ = fmt.Fprintf(os.Stderr, "fakecli: unknown tool %q\n", tool)
		os.Exit(127)
	}
}

func isProbe(args string) bool {
	return strings.Contains(args, "--format") || strings.Contains(args, "-o json")
}

func fail(msg string) int {
	_, _ = fmt.Fprintln(os.Stderr, msg)
	return 1
}

func docker(scenario string, argv []string, args string) int {
	if scenario == "daemon_down" {
		return fail("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")
	}
	if len(argv) == 0 {
		fmt.Println("Usage:  docker [OPTIONS] COMMAND")
		return 0
	}
	ps := "docker_ps_healthy.jsonl"
	if scenario == "crashloop" {
		ps = "docker_ps_crashloop.jsonl"
	}
	known := map[string]bool{}
	for _, l := range strings.Split(fixture(ps), "\n") {
		if i := strings.Index(l, `"Names":"`); i >= 0 {
			rest := l[i+9:]
			known[rest[:strings.IndexByte(rest, '"')]] = true
		}
	}
	switch {
	case args == "ps -a --format {{json .}}":
		fmt.Print(fixture(ps))
	case strings.HasPrefix(args, "images --format"):
		fmt.Print(fixture("docker_images.txt"))
	case argv[0] == "ps":
		fmt.Println("CONTAINER ID   IMAGE     COMMAND   STATUS    NAMES")
		for n := range known {
			fmt.Printf("0000000000     img       cmd       Up        %s\n", n)
		}
	case argv[0] == "logs":
		name := argv[len(argv)-1]
		if !known[name] {
			return fail("Error response from daemon: No such container: " + name)
		}
		if contains(argv, "-f") || contains(argv, "--follow") {
			return stream(name + " | log line")
		}
		fmt.Printf("%s | started\n%s | listening on :8080\n", name, name)
	case argv[0] == "exec":
		return interactive()
	case argv[0] == "stats":
		fmt.Println("CONTAINER   CPU %   MEM USAGE")
	default:
		fmt.Printf("docker %s: ok\n", args)
	}
	return 0
}

func kubectl(scenario string, argv []string, args string) int {
	if scenario == "daemon_down" {
		return fail("The connection to the server 127.0.0.1:6443 was refused - did you specify the right host or port?")
	}
	pods := "kubectl_pods_healthy.json"
	if scenario == "crashloop" {
		pods = "kubectl_pods_crashloop.json"
	}
	switch {
	case args == "config view --minify -o json" || args == "config view -o json":
		fmt.Print(fixture("kubectl_config_view.json"))
	case strings.HasPrefix(args, "get deployments -n ") && strings.HasSuffix(args, "-o json"):
		switch {
		case argv[3] != "shop":
			fmt.Print(`{"apiVersion":"v1","kind":"List","items":[]}`)
		case scenario == "crashloop":
			fmt.Print(fixture("kubectl_deployments.json"))
		default:
			fmt.Print(`{"apiVersion":"v1","kind":"List","items":[{"metadata":{"name":"web","namespace":"shop"},"status":{"replicas":1,"availableReplicas":1}}]}`)
		}
	case args == "get namespaces -o json":
		fmt.Print(fixture("kubectl_namespaces.json"))
	case strings.HasPrefix(args, "get pods -n ") && strings.HasSuffix(args, "-o json"):
		ns := argv[3]
		if ns != "shop" {
			fmt.Print(`{"apiVersion":"v1","kind":"List","items":[]}`)
		} else {
			fmt.Print(fixture(pods))
		}
	case len(argv) >= 2 && argv[0] == "get" && (argv[1] == "pods" || argv[1] == "po"):
		fmt.Println("NAME                  READY   STATUS             RESTARTS")
		if scenario == "crashloop" {
			fmt.Println("api-7f9c6d5b4-x2k8p   0/1     CrashLoopBackOff   7")
			fmt.Println("worker-2              0/1     ImagePullBackOff   0")
		}
		fmt.Println("web-1                 1/1     Running            0")
	case len(argv) >= 1 && argv[0] == "logs":
		if contains(argv, "-f") || contains(argv, "--follow") {
			return stream("log line")
		}
		fmt.Println("panic: config missing")
	case len(argv) >= 1 && argv[0] == "port-forward":
		fmt.Println("Forwarding from 127.0.0.1:8080 -> 80")
		return stream("")
	case len(argv) >= 1 && argv[0] == "exec":
		return interactive()
	case len(argv) >= 3 && argv[0] == "describe" && argv[2] == "missing":
		return fail(`Error from server (NotFound): pods "missing" not found`)
	default:
		fmt.Printf("kubectl %s: ok\n", args)
	}
	return 0
}

func contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

// stream prints a line periodically until SIGINT/SIGTERM.
func stream(line string) int {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for i := 0; ; i++ {
		select {
		case <-sig:
			fmt.Println("^C received")
			return 130
		case <-tick.C:
			if line != "" {
				fmt.Printf("%s %d\n", line, i)
			}
		}
	}
}

// interactive emulates a shell inside a container.
func interactive() int {
	in := bufio.NewScanner(os.Stdin)
	fmt.Print("/ # ")
	for in.Scan() {
		l := strings.TrimSpace(in.Text())
		if l == "exit" {
			return 0
		}
		fmt.Printf("echo: %s\n/ # ", l)
	}
	return 0
}
