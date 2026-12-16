package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type execPluginConfig struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
	Env     []struct {
		Name  string `yaml:"name"`
		Value string `yaml:"value"`
	} `yaml:"env"`
}

type Client struct {
	mu          sync.RWMutex
	ConfigPaths []string
	Contexts    []string
	ContextName string
	ClusterName string
	Server      string
	DefaultNS   string

	httpClient    *http.Client
	streamClient  *http.Client
	transport     *http.Transport
	bearerToken   string
	basicUser     string
	basicPass     string
	execMu        sync.Mutex
	execCfg       *execPluginConfig
	cachedTok     string
	cachedExp     time.Time
	metricsAPIVer string

	merged kubeConfigYAML
}

type kubeConfigYAML struct {
	CurrentContext string `yaml:"current-context"`
	Contexts       []struct {
		Name       string `yaml:"name"`
		sourceFile string
		Context    struct {
			Cluster   string `yaml:"cluster"`
			User      string `yaml:"user"`
			Namespace string `yaml:"namespace"`
		} `yaml:"context"`
	} `yaml:"contexts"`
	Clusters []struct {
		Name    string `yaml:"name"`
		baseDir string
		Cluster struct {
			Server                string `yaml:"server"`
			CAData                string `yaml:"certificate-authority-data"`
			CAFile                string `yaml:"certificate-authority"`
			InsecureSkipTLSVerify bool   `yaml:"insecure-skip-tls-verify"`
		} `yaml:"cluster"`
	} `yaml:"clusters"`
	Users []struct {
		Name    string `yaml:"name"`
		baseDir string
		User    struct {
			ClientCertData string            `yaml:"client-certificate-data"`
			ClientKeyData  string            `yaml:"client-key-data"`
			ClientCertFile string            `yaml:"client-certificate"`
			ClientKeyFile  string            `yaml:"client-key"`
			Token          string            `yaml:"token"`
			TokenFile      string            `yaml:"tokenFile"`
			Username       string            `yaml:"username"`
			Password       string            `yaml:"password"`
			AuthProvider   map[string]any    `yaml:"auth-provider"`
			Exec           *execPluginConfig `yaml:"exec"`
		} `yaml:"user"`
	} `yaml:"users"`
}

func defaultKubeconfigPaths(explicit string) []string {
	if explicit != "" {
		parts := filepath.SplitList(explicit)
		var out []string
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				out = append(out, strings.TrimSpace(p))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if env := os.Getenv("KUBECONFIG"); env != "" {
		parts := filepath.SplitList(env)
		var out []string
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				out = append(out, strings.TrimSpace(p))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".kube", "config")}
}

func DefaultKubeconfigPath() string {
	paths := defaultKubeconfigPaths("")
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

func resolveConfigRelPath(baseDir, p string) string {
	if p == "" || filepath.IsAbs(p) || baseDir == "" {
		return p
	}
	return filepath.Join(baseDir, p)
}

func DefaultKubeconfigPaths(explicit string) []string {
	return defaultKubeconfigPaths(explicit)
}

func NewClient(path string) (*Client, error) {
	return NewClientWithPaths(defaultKubeconfigPaths(path))
}

func NewClientWithPaths(rawPaths []string) (*Client, error) {
	var paths []string
	seenPath := map[string]bool{}
	for _, p := range rawPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if !seenPath[key] {
			seenPath[key] = true
			paths = append(paths, clean)
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no kubeconfig path configured")
	}

	var merged kubeConfigYAML
	var loadedPaths []string
	seenCtx := map[string]bool{}
	seenCl := map[string]bool{}
	seenUsr := map[string]bool{}
	loadedAny := false
	var lastErr error

	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			lastErr = err
			continue
		}
		var kc kubeConfigYAML
		if err := yaml.Unmarshal(raw, &kc); err != nil {
			lastErr = fmt.Errorf("parse %s: %w", p, err)
			continue
		}
		loadedAny = true
		loadedPaths = append(loadedPaths, p)
		baseDir := filepath.Dir(p)
		if merged.CurrentContext == "" && kc.CurrentContext != "" {
			merged.CurrentContext = kc.CurrentContext
		}
		for _, c := range kc.Contexts {
			if c.Name != "" && !seenCtx[c.Name] {
				seenCtx[c.Name] = true
				c.sourceFile = p
				merged.Contexts = append(merged.Contexts, c)
			}
		}
		for _, cl := range kc.Clusters {
			if cl.Name != "" && !seenCl[cl.Name] {
				seenCl[cl.Name] = true
				cl.baseDir = baseDir
				merged.Clusters = append(merged.Clusters, cl)
			}
		}
		for _, u := range kc.Users {
			if u.Name != "" && !seenUsr[u.Name] {
				seenUsr[u.Name] = true
				u.baseDir = baseDir
				merged.Users = append(merged.Users, u)
			}
		}
	}

	if !loadedAny {
		if lastErr != nil {
			return nil, fmt.Errorf("read kubeconfig: %w", lastErr)
		}
		return nil, fmt.Errorf("no kubeconfig found")
	}
	if len(merged.Clusters) == 0 {
		return nil, fmt.Errorf("no clusters defined in kubeconfig")
	}

	var ctxNames []string
	for _, c := range merged.Contexts {
		ctxNames = append(ctxNames, c.Name)
	}
	sort.Strings(ctxNames)

	client := &Client{
		ConfigPaths: loadedPaths,
		Contexts:    ctxNames,
		merged:      merged,
	}
	if err := client.SwitchContext(merged.CurrentContext); err != nil {
		return nil, err
	}
	return client, nil
}

func execPluginUnsupportedError(goos, command string) error {
	if goos == "android" || goos == "ios" {
		return fmt.Errorf("exec credential plugin %q is not supported on %s; use token or client-certificate authentication", command, goos)
	}
	return nil
}

// ValidateKubeconfigYAML checks that raw YAML is a usable kubeconfig containing at least one cluster.
func ValidateKubeconfigYAML(raw []byte) ([]ContextInfo, error) {
	if strings.TrimSpace(string(raw)) == "" {
		return nil, fmt.Errorf("kubeconfig YAML is empty")
	}
	var kc kubeConfigYAML
	if err := yaml.Unmarshal(raw, &kc); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if len(kc.Clusters) == 0 {
		return nil, fmt.Errorf("kubeconfig must define at least one cluster")
	}
	servers := make(map[string]string, len(kc.Clusters))
	for _, cl := range kc.Clusters {
		servers[cl.Name] = strings.TrimRight(cl.Cluster.Server, "/")
	}
	var out []ContextInfo
	for _, cx := range kc.Contexts {
		if cx.Name == "" {
			continue
		}
		out = append(out, ContextInfo{
			Name:      cx.Name,
			Cluster:   cx.Context.Cluster,
			User:      cx.Context.User,
			Server:    servers[cx.Context.Cluster],
			Namespace: cx.Context.Namespace,
		})
	}
	if len(out) == 0 {
		cl := kc.Clusters[0]
		out = append(out, ContextInfo{
			Name:    cl.Name,
			Cluster: cl.Name,
			Server:  strings.TrimRight(cl.Cluster.Server, "/"),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ContextInfos returns sorted metadata for every context merged into this Client.
func (c *Client) ContextInfos() []ContextInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()

	servers := make(map[string]string, len(c.merged.Clusters))
	for _, cl := range c.merged.Clusters {
		servers[cl.Name] = strings.TrimRight(cl.Cluster.Server, "/")
	}
	out := make([]ContextInfo, 0, len(c.merged.Contexts))
	for _, cx := range c.merged.Contexts {
		out = append(out, ContextInfo{
			Name:       cx.Name,
			Cluster:    cx.Context.Cluster,
			User:       cx.Context.User,
			Server:     servers[cx.Context.Cluster],
			Namespace:  cx.Context.Namespace,
			SourceFile: cx.sourceFile,
		})
	}
	if len(out) == 0 && c.ClusterName != "" {
		src := ""
		if len(c.ConfigPaths) > 0 {
			src = c.ConfigPaths[0]
		}
		name := c.ContextName
		if name == "" {
			name = c.ClusterName
		}
		out = append(out, ContextInfo{
			Name:       name,
			Cluster:    c.ClusterName,
			Server:     c.Server,
			Namespace:  c.DefaultNS,
			SourceFile: src,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (c *Client) DefaultNamespace() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.DefaultNS
}

func (c *Client) SwitchContext(targetCtx string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	kc := c.merged
	ctxName := targetCtx
	clusterName := kc.Clusters[0].Name
	userName := ""
	defaultNS := ""
	if len(kc.Users) > 0 {
		userName = kc.Users[0].Name
	}

	matched := false
	for _, cx := range kc.Contexts {
		if (ctxName != "" && cx.Name == ctxName) || (ctxName == "" && cx.Name == kc.CurrentContext) {
			ctxName = cx.Name
			clusterName = cx.Context.Cluster
			userName = cx.Context.User
			defaultNS = cx.Context.Namespace
			matched = true
			break
		}
	}
	if !matched && len(kc.Contexts) > 0 {
		cx := kc.Contexts[0]
		ctxName = cx.Name
		clusterName = cx.Context.Cluster
		userName = cx.Context.User
		defaultNS = cx.Context.Namespace
	}

	var server string
	tlsCfg := &tls.Config{}
	foundCluster := false
	for _, cl := range kc.Clusters {
		if cl.Name == clusterName {
			foundCluster = true
			server = strings.TrimRight(cl.Cluster.Server, "/")
			tlsCfg.InsecureSkipVerify = cl.Cluster.InsecureSkipTLSVerify
			var caPEM []byte
			if cl.Cluster.CAData != "" {
				decoded, err := base64.StdEncoding.DecodeString(cl.Cluster.CAData)
				if err != nil {
					return fmt.Errorf("decode certificate-authority-data for cluster %q: %w", cl.Name, err)
				}
				caPEM = decoded
			} else if cl.Cluster.CAFile != "" {
				caPath := resolveConfigRelPath(cl.baseDir, cl.Cluster.CAFile)
				read, err := os.ReadFile(caPath)
				if err != nil {
					return fmt.Errorf("read certificate-authority file %q for cluster %q: %w", caPath, cl.Name, err)
				}
				caPEM = read
			}
			if len(caPEM) > 0 {
				pool := x509.NewCertPool()
				if !pool.AppendCertsFromPEM(caPEM) {
					return fmt.Errorf("cluster %q certificate-authority contains no valid PEM certificates", cl.Name)
				}
				tlsCfg.RootCAs = pool
			}
			break
		}
	}
	if !foundCluster {
		return fmt.Errorf("cluster %q not found for context %q", clusterName, ctxName)
	}

	var token, basicUser, basicPass string
	var execCfg *execPluginConfig
	for _, u := range kc.Users {
		if u.Name == userName {
			token = u.User.Token
			if token == "" && u.User.TokenFile != "" {
				tokenPath := resolveConfigRelPath(u.baseDir, u.User.TokenFile)
				b, err := os.ReadFile(tokenPath)
				if err != nil {
					return fmt.Errorf("read token file %q for user %q: %w", tokenPath, u.Name, err)
				}
				token = strings.TrimSpace(string(b))
			}
			if token == "" && u.User.AuthProvider != nil {
				if cfgMap, ok := u.User.AuthProvider["config"].(map[string]any); ok {
					if idTok, ok := cfgMap["id-token"].(string); ok && idTok != "" {
						token = idTok
					} else if accTok, ok := cfgMap["access-token"].(string); ok && accTok != "" {
						token = accTok
					}
				}
			}
			basicUser = u.User.Username
			basicPass = u.User.Password
			execCfg = u.User.Exec

			var certPEM, keyPEM []byte
			if u.User.ClientCertData != "" {
				decoded, err := base64.StdEncoding.DecodeString(u.User.ClientCertData)
				if err != nil {
					return fmt.Errorf("decode client-certificate-data for user %q: %w", u.Name, err)
				}
				certPEM = decoded
			} else if u.User.ClientCertFile != "" {
				certPath := resolveConfigRelPath(u.baseDir, u.User.ClientCertFile)
				read, err := os.ReadFile(certPath)
				if err != nil {
					return fmt.Errorf("read client-certificate file %q for user %q: %w", certPath, u.Name, err)
				}
				certPEM = read
			}
			if u.User.ClientKeyData != "" {
				decoded, err := base64.StdEncoding.DecodeString(u.User.ClientKeyData)
				if err != nil {
					return fmt.Errorf("decode client-key-data for user %q: %w", u.Name, err)
				}
				keyPEM = decoded
			} else if u.User.ClientKeyFile != "" {
				keyPath := resolveConfigRelPath(u.baseDir, u.User.ClientKeyFile)
				read, err := os.ReadFile(keyPath)
				if err != nil {
					return fmt.Errorf("read client-key file %q for user %q: %w", keyPath, u.Name, err)
				}
				keyPEM = read
			}
			if len(certPEM) > 0 && len(keyPEM) > 0 {
				cert, err := tls.X509KeyPair(certPEM, keyPEM)
				if err != nil {
					return fmt.Errorf("load client cert: %w", err)
				}
				tlsCfg.Certificates = []tls.Certificate{cert}
			}
			if execCfg != nil && execCfg.Command != "" && token == "" && basicUser == "" && len(tlsCfg.Certificates) == 0 {
				if err := execPluginUnsupportedError(runtime.GOOS, execCfg.Command); err != nil {
					return err
				}
			}
			break
		}
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       tlsCfg,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
	}

	oldTransport := c.transport
	c.ContextName = ctxName
	c.ClusterName = clusterName
	c.Server = server
	c.DefaultNS = defaultNS
	c.bearerToken = token
	c.basicUser = basicUser
	c.basicPass = basicPass
	c.execCfg = execCfg
	c.cachedTok = ""
	c.cachedExp = time.Time{}
	c.metricsAPIVer = ""
	c.transport = transport
	c.httpClient = &http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
	}
	c.streamClient = &http.Client{
		Timeout:   0,
		Transport: transport,
	}
	if oldTransport != nil && oldTransport != transport {
		oldTransport.CloseIdleConnections()
	}
	return nil
}

func (c *Client) KubeconfigEnvValue() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.Join(c.ConfigPaths, string(filepath.ListSeparator))
}

func cloneKubeConfigYAML(src kubeConfigYAML) kubeConfigYAML {
	dst := src
	dst.Contexts = append(src.Contexts[:0:0], src.Contexts...)
	dst.Clusters = append(src.Clusters[:0:0], src.Clusters...)
	dst.Users = append(src.Users[:0:0], src.Users...)
	return dst
}

// CloneForContext returns a new Client for targetCtx that shares the already-loaded
// kubeconfig definition but has independent transport, auth state, server/context
// fields and caches. The receiver is left completely unchanged.
func (c *Client) CloneForContext(targetCtx string) (*Client, error) {
	c.mu.RLock()
	paths := append([]string(nil), c.ConfigPaths...)
	contexts := append([]string(nil), c.Contexts...)
	mergedCopy := cloneKubeConfigYAML(c.merged)
	c.mu.RUnlock()

	clone := &Client{
		ConfigPaths: paths,
		Contexts:    contexts,
		merged:      mergedCopy,
	}
	if err := clone.SwitchContext(targetCtx); err != nil {
		return nil, err
	}
	return clone, nil
}

func (c *Client) ActiveContext() (contextName, server string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ContextName, c.Server
}

// RestConfig builds a k8s.io/client-go *rest.Config matching Client's active context.
func (c *Client) RestConfig() (*rest.Config, error) {
	c.mu.RLock()
	paths := append([]string(nil), c.ConfigPaths...)
	ctxName := c.ContextName
	server := c.Server
	tok := c.bearerToken
	basicUser := c.basicUser
	basicPass := c.basicPass
	c.mu.RUnlock()

	if len(paths) > 0 {
		rules := &clientcmd.ClientConfigLoadingRules{Precedence: paths}
		overrides := &clientcmd.ConfigOverrides{CurrentContext: ctxName}
		cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
		if err == nil && cfg != nil {
			cfg.Timeout = 0
			c.mu.RLock()
			hasExec := c.execCfg != nil && c.execCfg.Command != ""
			c.mu.RUnlock()
			if cfg.ExecProvider != nil && hasExec {
				// Route exec credential plugins through Client.resolveBearerToken so they
				// run with CREATE_NO_WINDOW on Windows and share the coalesced token cache.
				cfg.ExecProvider = nil
				cfg.Wrap(func(rt http.RoundTripper) http.RoundTripper {
					return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
						if req.Header.Get("Authorization") == "" {
							if tok := c.resolveBearerToken(req.Context()); tok != "" {
								clone := req.Clone(req.Context())
								clone.Header.Set("Authorization", "Bearer "+tok)
								return rt.RoundTrip(clone)
							}
						}
						return rt.RoundTrip(req)
					})
				})
			}
			return cfg, nil
		}
	}

	if server == "" {
		return nil, fmt.Errorf("no Kubernetes API server configured")
	}
	return &rest.Config{
		Host:        server,
		BearerToken: tok,
		Username:    basicUser,
		Password:    basicPass,
	}, nil
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (c *Client) resolveBearerToken(ctx context.Context) string {
	c.mu.RLock()
	if c.bearerToken != "" {
		tok := c.bearerToken
		c.mu.RUnlock()
		return tok
	}
	if c.execCfg == nil || c.execCfg.Command == "" {
		c.mu.RUnlock()
		return ""
	}
	if c.cachedTok != "" && (c.cachedExp.IsZero() || time.Now().Add(30*time.Second).Before(c.cachedExp)) {
		tok := c.cachedTok
		c.mu.RUnlock()
		return tok
	}
	c.mu.RUnlock()

	// Serialize exec credential plugin invocations so concurrent startup LIST/WATCH
	// requests don't spawn dozens of duplicate kubelogin/aws-iam processes.
	c.execMu.Lock()
	defer c.execMu.Unlock()

	c.mu.RLock()
	if c.bearerToken != "" {
		tok := c.bearerToken
		c.mu.RUnlock()
		return tok
	}
	if c.execCfg == nil || c.execCfg.Command == "" {
		c.mu.RUnlock()
		return ""
	}
	if c.cachedTok != "" && (c.cachedExp.IsZero() || time.Now().Add(30*time.Second).Before(c.cachedExp)) {
		tok := c.cachedTok
		c.mu.RUnlock()
		return tok
	}
	execCfg := c.execCfg
	c.mu.RUnlock()

	cmd := exec.CommandContext(ctx, execCfg.Command, execCfg.Args...)
	configureExecCmd(cmd)
	cmd.Env = os.Environ()
	for _, ev := range execCfg.Env {
		cmd.Env = append(cmd.Env, ev.Name+"="+ev.Value)
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	var cred struct {
		Status struct {
			Token               string    `json:"token"`
			ExpirationTimestamp time.Time `json:"expirationTimestamp"`
		} `json:"status"`
	}
	if json.Unmarshal(out, &cred) != nil || cred.Status.Token == "" {
		return ""
	}

	c.mu.Lock()
	// Guard against context switch while exec plugin was running.
	if c.execCfg == execCfg {
		c.cachedTok = cred.Status.Token
		c.cachedExp = cred.Status.ExpirationTimestamp
	}
	c.mu.Unlock()
	return cred.Status.Token
}

func (c *Client) applyAuth(ctx context.Context, req *http.Request) {
	if tok := c.resolveBearerToken(ctx); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
		return
	}
	c.mu.RLock()
	basicUser := c.basicUser
	basicPass := c.basicPass
	c.mu.RUnlock()
	if basicUser != "" {
		req.SetBasicAuth(basicUser, basicPass)
	}
}

func formatHTTPError(statusCode int, respBody []byte) error {
	var kerr struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(respBody, &kerr) == nil && kerr.Message != "" {
		return fmt.Errorf("HTTP %d: %s", statusCode, kerr.Message)
	}
	return fmt.Errorf("HTTP %d: %s", statusCode, strings.TrimSpace(string(respBody)))
}

func (c *Client) doRequest(ctx context.Context, method, path, contentType string, body io.Reader) ([]byte, error) {
	c.mu.RLock()
	server := c.Server
	hc := c.httpClient
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, method, server+path, body)
	if err != nil {
		return nil, err
	}
	c.applyAuth(ctx, req)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if strings.Contains(path, "/log?") || strings.HasSuffix(path, "/log") {
		req.Header.Set("Accept", "text/plain, */*")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, formatHTTPError(resp.StatusCode, respBody)
	}
	return respBody, nil
}

func (c *Client) openStream(ctx context.Context, path, accept string) (io.ReadCloser, error) {
	c.mu.RLock()
	server := c.Server
	sc := c.streamClient
	if sc == nil {
		sc = c.httpClient
	}
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+path, nil)
	if err != nil {
		return nil, err
	}
	c.applyAuth(ctx, req)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := sc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return nil, formatHTTPError(resp.StatusCode, b)
	}
	return resp.Body, nil
}

func (c *Client) do(ctx context.Context, method, path string) ([]byte, error) {
	return c.doRequest(ctx, method, path, "", nil)
}
