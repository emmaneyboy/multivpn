package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"sync"
	"time"
)

// CloneStatus represents the health state of a dnstt clone
type CloneStatus int

const (
	CloneHealthy CloneStatus = iota
	CloneDegraded
	CloneReconnecting
	CloneQuarantined
	CloneDisabled
)

func (s CloneStatus) String() string {
	switch s {
	case CloneHealthy:
		return "Healthy"
	case CloneDegraded:
		return "Degraded"
	case CloneReconnecting:
		return "Reconnecting"
	case CloneQuarantined:
		return "Quarantined"
	case CloneDisabled:
		return "Disabled"
	}
	return "Unknown"
}

// Clone represents a single dnstt/SSH tunnel clone
type Clone struct {
	ID        string
	Index      int
	Status     CloneStatus
	CreatedAt  time.Time
	Resolvers  []*Resolver
	AssignedResolvers map[int]*Resolver
	Stats      CloneStats
	Latency    time.Duration
	LoadFactor float64
	ActiveSessions int
	Mu         sync.Mutex
}

// CloneStats holds traffic and performance stats for a clone
type CloneStats struct {
	RXBytes    uint64
	TXBytes    uint64
	TotalBytes uint64
	RXPackets  uint64
	TXPackets  uint64
	TotalPackets uint64
	LastRXTime time.Time
	LastTXTime time.Time
	RTT        time.Duration
}

// Resolver represents a DNS resolver (from the resolver list)
type Resolver struct {
	ID        string
	Endpoint  string // e.g., "45.63.125.157:443"
	PublicKey string
	Enabled   bool
	Latency   time.Duration
	Status    string // "online", "offline", "rate_limited"
}

// Profile represents a DNSTT configuration profile
type Profile struct {
	ID        string
	Name      string
	Domain    string
	PublicKey string
	SSHHost   string
	SSHUser   string
	SSHKey    string
	CreatedAt time.Time
	Clones    []*Clone // clones spawned from this profile
	Mu        sync.RWMutex
}

// ProfileManager manages CRUD operations on profiles
type ProfileManager struct {
	Profiles map[string]*Profile
	Mu       sync.RWMutex
	// CloneManager is the owning CloneManager (back-reference set by
	// NewCloneManager); nil for a standalone ProfileManager.
	CloneManager *CloneManager
}

// NewProfileManager creates a new ProfileManager
func NewProfileManager() *ProfileManager {
	return &ProfileManager{
		Profiles: make(map[string]*Profile),
	}
}

// CreateProfile creates a new profile
func (pm *ProfileManager) CreateProfile(name, domain, publicKey, sshHost, sshUser, sshKey string) *Profile {
	pm.Mu.Lock()
	defer pm.Mu.Unlock()

	p := &Profile{
		ID:        fmt.Sprintf("profile_%d", time.Now().Unix()),
		Name:      name,
		Domain:    domain,
		PublicKey: publicKey,
		SSHHost:   sshHost,
		SSHUser:   sshUser,
		SSHKey:    sshKey,
		CreatedAt: time.Now(),
	}
	pm.Profiles[p.ID] = p
	return p
}

// GetProfile retrieves a profile by ID
func (pm *ProfileManager) GetProfile(id string) (*Profile, error) {
	pm.Mu.RLock()
	defer pm.Mu.RUnlock()

	p, ok := pm.Profiles[id]
	if !ok {
		return nil, fmt.Errorf("profile not found: %s", id)
	}
	return p, nil
}

// UpdateProfile updates profile settings
func (pm *ProfileManager) UpdateProfile(id string, updates map[string]string) error {
	pm.Mu.Lock()
	defer pm.Mu.Unlock()

	p, ok := pm.Profiles[id]
	if !ok {
		return fmt.Errorf("profile not found: %s", id)
	}

	for k, v := range updates {
		switch k {
		case "name":
			p.Name = v
		case "domain":
			p.Domain = v
		case "public_key":
			p.PublicKey = v
		case "ssh_host":
			p.SSHHost = v
		case "ssh_user":
			p.SSHUser = v
		case "ssh_key":
			p.SSHKey = v
		}
	}
	return nil
}

// DeleteProfile deletes a profile
func (pm *ProfileManager) DeleteProfile(id string) error {
	pm.Mu.Lock()
	defer pm.Mu.Unlock()

	// Also delete all clones associated with this profile
	if p, ok := pm.Profiles[id]; ok {
		for _, clone := range p.Clones {
			clone.Mu.Lock()
			clone.Status = CloneDisabled
			clone.Mu.Unlock()
		}
		delete(pm.Profiles, id)
	}
	return nil
}

// CloneManager manages dnstt clones with fault isolation
type CloneManager struct {
	Profiles    *ProfileManager
	Clones      map[string]*Clone // all clones by ID
	Mu          sync.RWMutex
	LBStrategy  LoadBalancingStrategy
	ResolverList []*Resolver
	ResolverMu  sync.RWMutex
}

// LoadBalancingStrategy defines the load balancing approach
type LoadBalancingStrategy int

const (
	LBRoundRobin LoadBalancingStrategy = iota
LBLeastConnections
LBLeastLoad
LBLatencyWeighted
LBFailover
)

func (s LoadBalancingStrategy) String() string {
	switch s {
	case LBRoundRobin:
		return "Round-Robin"
	case LBLeastConnections:
		return "Least Active Connections"
	case LBLeastLoad:
		return "Least Load"
	case LBLatencyWeighted:
		return "Latency / RTT Weighted"
	case LBFailover:
		return "Failover / Priority"
	}
	return "Unknown"
}

// NewCloneManager creates a new CloneManager
func NewCloneManager() *CloneManager {
	cm := &CloneManager{
		Profiles:    NewProfileManager(),
		Clones:      make(map[string]*Clone),
		LBStrategy:  LBRoundRobin,
		ResolverList: make([]*Resolver, 0),
	}
	cm.Profiles.CloneManager = cm
	return cm
}

// AddResolver adds a resolver to the resolver list
func (cm *CloneManager) AddResolver(ep, pubKey string) *Resolver {
	r := &Resolver{
		ID:        fmt.Sprintf("resolver_%d", time.Now().Unix()),
		Endpoint:  ep,
		PublicKey: pubKey,
		Enabled:   true,
	}
	cm.ResolverMu.Lock()
	cm.ResolverList = append(cm.ResolverList, r)
	cm.ResolverMu.Unlock()
	return r
}

// RemoveResolver removes a resolver from the list
func (cm *CloneManager) RemoveResolver(id string) error {
	cm.ResolverMu.Lock()
	defer cm.ResolverMu.Unlock()

	var remaining []*Resolver
	for _, r := range cm.ResolverList {
		if r.ID != id {
			remaining = append(remaining, r)
		}
	}
	cm.ResolverList = remaining
	return nil
}

// GetHealthyClones returns all clones in Healthy or Degraded status
func (cm *CloneManager) GetHealthyClones() []*Clone {
	cm.Mu.RLock()
	defer cm.Mu.RUnlock()

	var healthy []*Clone
	for _, clone := range cm.Clones {
		if clone.Status >= CloneHealthy && clone.Status <= CloneDegraded {
			healthy = append(healthy, clone)
		}
	}
	return healthy
}

// GetCloneByID retrieves a clone by its ID
func (cm *CloneManager) GetCloneByID(id string) (*Clone, error) {
	cm.Mu.RLock()
	defer cm.Mu.RUnlock()

	clone, ok := cm.Clones[id]
	if !ok {
		return nil, fmt.Errorf("clone not found: %s", id)
	}
	return clone, nil
}

// CreateClone spawns a new dnstt clone from a profile
func (cm *CloneManager) CreateClone(profileID string) (*Clone, error) {
	profile, err := cm.Profiles.GetProfile(profileID)
	if err != nil {
		return nil, err
	}

	clone := &Clone{
		ID:        fmt.Sprintf("clone_%d", time.Now().Unix()),
		Index:     len(profile.Clones),
		Status:    CloneHealthy,
		Resolvers: make([]*Resolver, 0),
		AssignedResolvers: make(map[int]*Resolver),
		Stats:     CloneStats{},
		CreatedAt: time.Now(),
	}

	cm.Mu.Lock()
	cm.Clones[clone.ID] = clone
	profile.Clones = append(profile.Clones, clone)
	cm.Mu.Unlock()

	return clone, nil
}

// DeleteClone tears down a specific clone only
func (cm *CloneManager) DeleteClone(id string) error {
	cm.Mu.Lock()
	defer cm.Mu.Unlock()

	clone, ok := cm.Clones[id]
	if !ok {
		return fmt.Errorf("clone not found: %s", id)
	}

	// Mark as disabled first
	clone.Status = CloneDisabled

	// Remove from profile
	if len(clone.Resolvers) > 0 {
		// Return resolvers to pool
	}

	delete(cm.Clones, id)

	// Remove from profile's clone list
	for _, profile := range cm.Profiles.Profiles {
		var remaining []*Clone
		for _, c := range profile.Clones {
			if c.ID != id {
				remaining = append(remaining, c)
			}
		}
		profile.Clones = remaining
	}

	return nil
}

// ReconcileClones reconciles clone state after edits, preserving healthy clones
func (cm *CloneManager) ReconcileClones() error {
	cm.Mu.Lock()
	defer cm.Mu.Unlock()

	// Collect all profile clone lists
	profileClones := make(map[string][]*Clone)
	for profileID, profile := range cm.Profiles.Profiles {
		profileClones[profileID] = profile.Clones
	}

	// Rebuild the clones map ensuring no duplicates
	newClones := make(map[string]*Clone)
	for _, clones := range profileClones {
		for _, clone := range clones {
			if _, exists := newClones[clone.ID]; !exists {
				newClones[clone.ID] = clone
			}
		}
	}

	// Preserve status for existing clones, reset disabled ones
	for _, clone := range newClones {
		if clone.Status == CloneDisabled {
			clone.Status = CloneHealthy // reset on reconcile
		}
	}

	cm.Clones = newClones
	return nil
}

// AssignResolverToClone assigns a resolver to a clone by index
func (cm *CloneManager) AssignResolverToClone(cloneID string, resolverIndex int, resolver *Resolver) error {
	cm.Mu.Lock()
	defer cm.Mu.Unlock()

	clone, ok := cm.Clones[cloneID]
	if !ok {
		return fmt.Errorf("clone not found: %s", cloneID)
	}

	if resolverIndex >= len(clone.Resolvers) {
		clone.Resolvers = append(clone.Resolvers, resolver)
	} else {
		clone.Resolvers[resolverIndex] = resolver
	}

	clone.AssignedResolvers[resolverIndex] = resolver
	return nil
}

// UnassignResolverFromClone unassigns a resolver from a clone
func (cm *CloneManager) UnassignResolverFromClone(cloneID string, resolverIndex int) error {
	cm.Mu.Lock()
	defer cm.Mu.Unlock()

	clone, ok := cm.Clones[cloneID]
	if !ok {
		return fmt.Errorf("clone not found: %s", cloneID)
	}

	if resolverIndex < len(clone.Resolvers) {
		clone.Resolvers[resolverIndex] = nil
		// Shift remaining resolvers down
		for i := resolverIndex; i < len(clone.Resolvers)-1; i++ {
			clone.Resolvers[i] = clone.Resolvers[i+1]
		}
		clone.Resolvers = clone.Resolvers[:len(clone.Resolvers)-1]
	}

	delete(clone.AssignedResolvers, resolverIndex)
	return nil
}

// GetResolverStats returns stats for a specific resolver
type ResolverStats struct {
	RXBytes   uint64
	TXBytes   uint64
	TotalPackets uint64
	ErrorPackets uint64
	RTT       time.Duration
	Status    string
}

// TrafficStats holds overall and per-clone traffic statistics
type TrafficStats struct {
	Overall CloneStats
	Clones  map[string]CloneStats
	Mu      sync.RWMutex
}

// NewTrafficStats creates new traffic stats
func NewTrafficStats() *TrafficStats {
	return &TrafficStats{
		Clones: make(map[string]CloneStats),
	}
}

// RecordBytes records byte traffic for a clone
func (ts *TrafficStats) RecordBytes(cloneID string, rx, tx uint64) {
	ts.Mu.Lock()
	defer ts.Mu.Unlock()

	stats := ts.Clones[cloneID]
	stats.RXBytes += rx
	stats.TXBytes += tx
	stats.TotalBytes += rx + tx
	ts.Clones[cloneID] = stats
	ts.Overall.RXBytes += rx
	ts.Overall.TXBytes += tx
	ts.Overall.TotalBytes += rx + tx
}

// RecordPacket records packet traffic for a clone
func (ts *TrafficStats) RecordPacket(cloneID string) {
	ts.Mu.Lock()
	defer ts.Mu.Unlock()

	stats := ts.Clones[cloneID]
	stats.TotalPackets++
	ts.Clones[cloneID] = stats
	ts.Overall.TotalPackets++
}

// ResetStats resets all traffic counters
func (ts *TrafficStats) ResetStats() {
	ts.Mu.Lock()
	defer ts.Mu.Unlock()

	ts.Overall = CloneStats{}
	for id := range ts.Clones {
		ts.Clones[id] = CloneStats{}
	}
}

// PingTestResult represents the result of a connectivity test
type PingTestResult struct {
	CloneID   string
	Success   bool
	RTT       time.Duration
	Error     string
	Timestamp time.Time
}

// CloneHealth represents the health state of a clone for UI display
type CloneHealth struct {
	Status    CloneStatus
	Latency   time.Duration
	LastSeen  time.Time
	ActiveSessions int
	LoadFactor float64 // 0.0 to 1.0
}

// NewCloneHealth creates a new CloneHealth
func NewCloneHealth(status CloneStatus, latency time.Duration, lastSeen time.Time) CloneHealth {
	return CloneHealth{
		Status:       status,
		Latency:      latency,
		LastSeen:     lastSeen,
		ActiveSessions: 0,
		LoadFactor:   0.0,
	}
}

// HealthUpdater periodically updates clone health state
type HealthUpdater struct {
	cloneManager *CloneManager
	stopCh       chan struct{}
	wg           sync.WaitGroup
}

// StartHealthUpdates begins periodic health checks
func (hu *HealthUpdater) StartHealthUpdates(cm *CloneManager, interval time.Duration) {
	hu.cloneManager = cm
	hu.stopCh = make(chan struct{})
	go hu.updateLoop(interval)
}

func (hu *HealthUpdater) updateLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			hu.checkCloneHealth()
		case <-hu.stopCh:
			return
		}
	}
}

func (hu *HealthUpdater) checkCloneHealth() {
	healthyClones := hu.cloneManager.GetHealthyClones()

	for _, clone := range healthyClones {
		clone.Mu.Lock()

		// Simple health check: if recently active, keep healthy
		// In a real implementation, this would test actual connectivity
		if clone.Status == CloneReconnecting {
			// Exponential backoff logic
			clone.Status = CloneDegraded
		}

		clone.Mu.Unlock()
	}
}

// SOCKS5Proxy represents a local SOCKS5 proxy balancer
type SOCKS5Proxy struct {
	Addr    string // "127.0.0.1:10808"
	listener net.Listener
	mu       sync.Mutex
	clones   map[string]*Clone // clones serving this proxy
	cloneManager *CloneManager
	mu2      sync.RWMutex
}

// NewSOCKS5Proxy creates a new SOCKS5 proxy balancer
func NewSOCKS5Proxy(addr string) *SOCKS5Proxy {
	return &SOCKS5Proxy{
		Addr:    addr,
		clones:  make(map[string]*Clone),
	}
}

// Start begins listening for SOCKS5 connections
func (sp *SOCKS5Proxy) Start(cloneManager *CloneManager) error {
	addr := sp.Addr
	if sp.listener != nil {
		sp.listener.Close()
	}

	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	sp.mu2.Lock()
	sp.cloneManager = cloneManager
	sp.clones = cloneManager.Clones
	sp.mu2.Unlock()

	sp.listener = l

	go sp.acceptLoop()
	return nil
}

// Stop stops the SOCKS5 proxy listener
func (sp *SOCKS5Proxy) Stop() error {
	if sp.listener != nil {
		return sp.listener.Close()
	}
	return nil
}

func (sp *SOCKS5Proxy) acceptLoop() {
	for {
		conn, err := sp.listener.Accept()
		if err != nil {
			return // listener closed
		}

		// Handle connection with load balancing
		go sp.handleConn(conn)
	}
}

func (sp *SOCKS5Proxy) handleConn(conn net.Conn) {
	// Select a healthy clone using current load balancing strategy
	clone := sp.selectClone()

	if clone == nil {
		conn.Close()
		return
	}

	clone.Mu.Lock()
	// Increment load tracking
	clone.LoadFactor += 0.1
	if clone.LoadFactor > 1.0 {
		clone.LoadFactor = 1.0
	}
	clone.Mu.Unlock()

	// Handle SOCKS5 handshake and proxying
	// ... (simplified for this example)
	_, _ = conn, clone
}

// selectClone selects a clone using the current load balancing strategy
func (sp *SOCKS5Proxy) selectClone() *Clone {
	healthyClones := sp.getHealthyClones()

	if len(healthyClones) == 0 {
		return nil
	}

	var selected *Clone
	switch sp.cloneManager.LBStrategy {
	case LBRoundRobin:
		// Simple round-robin - in production would use an atomic counter
		selected = healthyClones[0]
	case LBLeastConnections:
		// Select clone with lowest load factor
		for _, c := range healthyClones {
			if selected == nil || c.LoadFactor < selected.LoadFactor {
				selected = c
			}
		}
	case LBLeastLoad:
		// Similar to least connections
		for _, c := range healthyClones {
			if selected == nil || c.LoadFactor < selected.LoadFactor {
				selected = c
			}
		}
	case LBLatencyWeighted:
		// Weight by latency - lower latency gets higher weight
		var best *Clone
		for _, c := range healthyClones {
			if best == nil || c.Latency < best.Latency {
				best = c
			}
		}
		selected = best
	case LBFailover:
		// First healthy clone, failover on next call
		selected = healthyClones[0]
	}

	if selected != nil {
		selected.Mu.Lock()
		selected.LoadFactor = 0.0 // reset after selection
		selected.Mu.Unlock()
	}

	return selected
}

func (sp *SOCKS5Proxy) getHealthyClones() []*Clone {
	var healthy []*Clone
	for _, clone := range sp.cloneManager.Clones {
		if clone.Status >= CloneHealthy && clone.Status <= CloneDegraded {
			healthy = append(healthy, clone)
		}
	}
	return healthy
}

// UDPEndpoint represents a udpgw forwarding endpoint
type UDPEndpoint struct {
	LocalAddr string // e.g., "127.0.0.1:7300"
	RemoteClone *Clone // the clone this is pinned to
	RemoteAddr string // remote address
	conn      net.PacketConn
	mu        sync.Mutex
	stopCh    chan struct{}
}

// NewUDPEndpoint creates a new UDP endpoint for udpgw forwarding
func NewUDPEndpoint(localAddr, remoteAddr string, clone *Clone) *UDPEndpoint {
	return &UDPEndpoint{
		LocalAddr:   localAddr,
		RemoteAddr:  remoteAddr,
		RemoteClone: clone,
		stopCh:      make(chan struct{}),
	}
}

// Start begins UDP forwarding
func (ue *UDPEndpoint) Start() error {
	addr := ue.LocalAddr
	// Parse remote address
	_, err := url.Parse("udp://" + ue.RemoteAddr)
	if err != nil {
		return fmt.Errorf("invalid remote address: %w", err)
	}

	l, err := net.ListenPacket("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	ue.conn = l
	go ue.forwardLoop()
	return nil
}

// Stop stops UDP forwarding
func (ue *UDPEndpoint) Stop() {
	close(ue.stopCh)
	if ue.conn != nil {
		ue.conn.Close()
	}
}

func (ue *UDPEndpoint) forwardLoop() {
	buf := make([]byte, 4096)

	for {
		select {
		case <-ue.stopCh:
			return
		default:
			ue.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
			n, addr, err := ue.conn.ReadFrom(buf)
			if err != nil {
				continue
			}

			// Forward to remote clone's SSH tunnel
			// In production, this would send through the SSH direct-tcpip channel
			_ = addr
			_ = n
			_ = buf
		}
	}
}

// SSHChannel represents an SSH direct-tcpip channel
type SSHChannel struct {
	ID        string
	CloneID   string
	LocalAddr string
	RemoteAddr string
	Conn      net.Conn
	Mu        sync.Mutex
	Active    bool
	CreatedAt time.Time
}

// SSHTransport manages SSH connections to dnstt clones
type SSHTransport struct {
	Clones      map[string]*SSHChannel
	Mu          sync.RWMutex
	ReconnectInterval time.Duration
	MaxRetries      int
}

// NewSSHTransport creates a new SSH transport
func NewSSHTransport() *SSHTransport {
	return &SSHTransport{
		Clones:      make(map[string]*SSHChannel),
		ReconnectInterval: 5 * time.Second,
		MaxRetries:      3,
	}
}

// AddClone adds an SSH channel for a clone
func (st *SSHTransport) AddClone(cloneID, localAddr, remoteAddr string) error {
	st.Mu.Lock()
	defer st.Mu.Unlock()

	channel := &SSHChannel{
		ID:        fmt.Sprintf("ssh_%s", cloneID),
		CloneID:   cloneID,
		LocalAddr: localAddr,
		RemoteAddr: remoteAddr,
		Active:    true,
		CreatedAt: time.Now(),
	}

	st.Clones[cloneID] = channel
	return nil
}

// RemoveClone removes an SSH channel for a clone
func (st *SSHTransport) RemoveClone(cloneID string) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	delete(st.Clones, cloneID)
}

// GetChannel returns the SSH channel for a clone
func (st *SSHTransport) GetChannel(cloneID string) (*SSHChannel, bool) {
	st.Mu.RLock()
	defer st.Mu.RUnlock()

	channel, ok := st.Clones[cloneID]
	return channel, ok
}

// StartSSH initiates SSH connection to a clone
func (st *SSHTransport) StartSSH(cloneID string) error {
	channel, ok := st.GetChannel(cloneID)
	if !ok {
		return st.AddClone(cloneID, "127.0.0.1:22", "clone."+cloneID+".local:22")
	}

	// In a real implementation, this would use golang.org/x/crypto/ssh
	// to establish an SSH connection to the dnstt tunnel
	_ = channel
	return nil
}

// StopSSH terminates SSH connection to a clone
func (st *SSHTransport) StopSSH(cloneID string) {
	st.Mu.Lock()
	defer st.Mu.Unlock()

	if channel, ok := st.Clones[cloneID]; ok {
		channel.Conn.Close()
		channel.Active = false
	}
}

// CloneRecovery represents the recovery state for a failing clone
type CloneRecovery struct {
	CloneID    string
	Status     CloneStatus
	Attempts   int
	LastAttempt time.Time
	Backoff    time.Duration
	Mu         sync.Mutex
}

// NewCloneRecovery creates a new CloneRecovery tracker
func NewCloneRecovery(cloneID string) *CloneRecovery {
	return &CloneRecovery{
		CloneID:    cloneID,
		Status:     CloneDegraded,
		Backoff:    time.Second,
		LastAttempt: time.Now(),
	}
}

// RecordFailure records a failure and returns the next backoff duration
func (cr *CloneRecovery) RecordFailure() time.Duration {
	cr.Mu.Lock()
	defer cr.Mu.Unlock()

	cr.Attempts++
	cr.LastAttempt = time.Now()

	// Exponential backoff: 1s, 2s, 4s, 8s, 16s, capped at 60s
	next := cr.Backoff * 2
	if next > 60*time.Second {
		next = 60 * time.Second
	}
	cr.Backoff = next
	return next
}

// ResetRecovery resets the recovery state after success
func (cr *CloneRecovery) ResetRecovery() {
	cr.Mu.Lock()
	defer cr.Mu.Unlock()

	cr.Attempts = 0
	cr.Backoff = time.Second
	cr.LastAttempt = time.Time{}
	cr.Status = CloneHealthy
}

// ContextCancellationGuard ensures proper context cancellation across goroutines
type ContextCancellationGuard struct {
	ctx        context.Context
	cancel     context.CancelFunc
	once       sync.Once
	waitGroup  sync.WaitGroup
}

// NewContextCancellationGuard creates a new guard
func NewContextCancellationGuard() *ContextCancellationGuard {
	ctx, cancel := context.WithCancel(context.Background())
	return &ContextCancellationGuard{
		ctx:    ctx,
		cancel: cancel,
	}
}

// Add waits for a goroutine to complete before cancellation
func (g *ContextCancellationGuard) Add() {
	g.waitGroup.Add(1)
}

// Done signals that a goroutine has completed
func (g *ContextCancellationGuard) Done() {
	g.waitGroup.Done()
}

// Wait blocks until all goroutines have completed
func (g *ContextCancellationGuard) Wait() {
	g.waitGroup.Wait()
}

// Cancel cancels the context and waits for all goroutines
func (g *ContextCancellationGuard) Cancel() {
	g.once.Do(func() {
		g.cancel()
		g.Wait()
	})
}

// JSON serializable types for persistence

// ProfileJSON is a JSON-serializable profile
type ProfileJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Domain    string   `json:"domain"`
	PublicKey string   `json:"public_key"`
	SSHHost   string   `json:"ssh_host"`
	SSHUser   string   `json:"ssh_user"`
	SSHKey    string   `json:"ssh_key"`
	CreatedAt string   `json:"created_at"`
	CloneIDs  []string `json:"clone_ids"`
}

// CloneJSON is a JSON-serializable clone
type CloneJSON struct {
	ID        string     `json:"id"`
	Index     int        `json:"index"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"created_at"`
	ResolverIDs []string `json:"resolver_ids"`
	Stats     CloneStatsJSON `json:"stats"`
}

// CloneStatsJSON is a JSON-serializable clone stats
type CloneStatsJSON struct {
	RXBytes    uint64 `json:"rx_bytes"`
	TXBytes    uint64 `json:"tx_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
	RXPackets  uint64 `json:"rx_packets"`
	TXPackets  uint64 `json:"tx_packets"`
	TotalPackets uint64 `json:"total_packets"`
}

// ResolverJSON is a JSON-serializable resolver
type ResolverJSON struct {
	ID        string `json:"id"`
	Endpoint  string `json:"endpoint"`
	PublicKey string `json:"public_key"`
	Enabled   bool   `json:"enabled"`
}

// MarshalClone converts Clone to JSON
func (c *Clone) MarshalClone() (CloneJSON, error) {
	return CloneJSON{
		ID:        c.ID,
		Index:     c.Index,
		Status:    c.Status.String(),
		CreatedAt: c.CreatedAt.String(),
		ResolverIDs: func() []string {
			ids := make([]string, len(c.Resolvers))
			for i, r := range c.Resolvers {
				ids[i] = r.ID
			}
			return ids
		}(),
		Stats: CloneStatsJSON{
			RXBytes:    c.Stats.RXBytes,
			TXBytes:    c.Stats.TXBytes,
			TotalBytes: c.Stats.TotalBytes,
			RXPackets:  c.Stats.RXPackets,
			TXPackets:  c.Stats.TXPackets,
			TotalPackets: c.Stats.TotalPackets,
		},
	}, nil
}

// UnmarshalCloneJSON converts JSON to Clone
func UnmarshalCloneJSON(data []byte) (*Clone, error) {
	var cloneJSON CloneJSON
	if err := json.Unmarshal(data, &cloneJSON); err != nil {
		return nil, err
	}

	status, err := stringFromStatus(cloneJSON.Status)
	if err != nil {
		return nil, err
	}

	clone := &Clone{
		ID:        cloneJSON.ID,
		Index:     cloneJSON.Index,
		Status:    status,
		CreatedAt: parseTime(cloneJSON.CreatedAt),
		Resolvers: make([]*Resolver, 0),
		AssignedResolvers: make(map[int]*Resolver),
		Stats: CloneStats{
			RXBytes:      cloneJSON.Stats.RXBytes,
			TXBytes:      cloneJSON.Stats.TXBytes,
			TotalBytes:   cloneJSON.Stats.TotalBytes,
			RXPackets:    cloneJSON.Stats.RXPackets,
			TXPackets:    cloneJSON.Stats.TXPackets,
			TotalPackets: cloneJSON.Stats.TotalPackets,
		},
	}

	return clone, nil
}

func stringFromStatus(s string) (CloneStatus, error) {
	switch s {
	case "Healthy":
		return CloneHealthy, nil
	case "Degraded":
		return CloneDegraded, nil
	case "Reconnecting":
		return CloneReconnecting, nil
	case "Quarantined":
		return CloneQuarantined, nil
	case "Disabled":
		return CloneDisabled, nil
	default:
		return CloneHealthy, fmt.Errorf("unknown clone status: %s", s)
	}
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Configuration types

// VPNConfiguration holds all VPN configuration
type VPNConfiguration struct {
	ProfileID      string        `json:"profile_id"`
	CloneManager   *CloneManager `json:"-"`
	SOCKS5Proxy    *SOCKS5Proxy  `json:"-"`
	UDPEndpoints   map[string]*UDPEndpoint `json:"-"`
	LBStrategy     LoadBalancingStrategy `json:"lb_strategy"`
	KeepAliveSec   int             `json:"keep_alive_sec"`
	KeepAliveHost  string          `json:"keep_alive_host,omitempty"`
	KeepAlivePort  int             `json:"keep_alive_port,omitempty"`
	Enabled        bool           `json:"enabled"`
}

// NewVPNConfiguration creates a new VPN configuration
func NewVPNConfiguration(profileID string, lbStrategy LoadBalancingStrategy, keepAliveSec int) *VPNConfiguration {
	return &VPNConfiguration{
		ProfileID:      profileID,
		LBStrategy:     lbStrategy,
		KeepAliveSec:  keepAliveSec,
		KeepAliveHost:  "127.0.0.1",
		KeepAlivePort:  7300,
		Enabled:        false,
		UDPEndpoints:   make(map[string]*UDPEndpoint),
	}
}

// StartVPNService starts the VPN service setup
func StartVPNService(ctx context.Context, config *VPNConfiguration) error {
	// Initialize SOCKS5 proxy
	socks5 := NewSOCKS5Proxy("127.0.0.1:10808")
	config.SOCKS5Proxy = socks5

	// Start the SOCKS5 listener
	if err := socks5.Start(config.CloneManager); err != nil {
		return fmt.Errorf("failed to start SOCKS5 proxy: %w", err)
	}

	// Initialize UDP endpoints
	config.UDPEndpoints = make(map[string]*UDPEndpoint)

	// In a real Android implementation, this would:
	// 1. Call VpnService.prepare()
	// 2. Call VpnService.start()
	// 3. Configure TUN device
	// 4. Set up traffic routing

	_ = ctx
	return nil
}

// StopVPNService stops the VPN service and cleans up resources
func StopVPNService(config *VPNConfiguration) {
	// Stop UDP endpoints first
	for _, endpoint := range config.UDPEndpoints {
		endpoint.Stop()
	}
	config.UDPEndpoints = make(map[string]*UDPEndpoint)

	// Stop SOCKS5 proxy
	if config.SOCKS5Proxy != nil {
		config.SOCKS5Proxy.Stop()
	}

	// Disable all clones
	for _, clone := range config.CloneManager.Clones {
		clone.Status = CloneDisabled
	}
}

// ProfileMerge represents the result of merging two or more profiles
type ProfileMerge struct {
	ID          string
	SourceProfiles []string // profile IDs that were merged
	CloneCounts map[string]int // source profile ID -> number of clones to spawn
	NewProfile  *Profile
	CreatedAt time.Time
}

// NewProfileMerge creates a new profile merge operation
func NewProfileMerge(sourceProfiles []string, cloneCounts map[string]int) *ProfileMerge {
	mergeID := fmt.Sprintf("merge_%d", time.Now().Unix())

	return &ProfileMerge{
		ID:          mergeID,
		SourceProfiles: sourceProfiles,
		CloneCounts: cloneCounts,
		CreatedAt: time.Now(),
	}
}

// ReconcileProfileMerge spawns clones from merged profiles according to clone counts
func (pm *ProfileManager) ReconcileProfileMerge(m *ProfileMerge) error {
	if pm.CloneManager == nil {
		return fmt.Errorf("profile manager has no clone manager")
	}
	for _, srcID := range m.SourceProfiles {
		_, err := pm.GetProfile(srcID)
		if err != nil {
			return fmt.Errorf("source profile not found: %s", srcID)
		}

		cloneCount, ok := m.CloneCounts[srcID]
		if !ok {
			continue
		}

		for i := 0; i < cloneCount; i++ {
			clone, err := pm.CloneManager.CreateClone(srcID)
			if err != nil {
				return fmt.Errorf("failed to create clone from profile %s: %w", srcID, err)
			}

			// Assign some resolvers to the new clone
			pm.CloneManager.assignResolversToClone(clone)
		}
	}

	return nil
}

// assignResolversToClone assigns resolvers from the resolver list to a clone
func (cm *CloneManager) assignResolversToClone(clone *Clone) {
	cm.ResolverMu.RLock()
	resolvers := cm.ResolverList
	cm.ResolverMu.RUnlock()

	if len(resolvers) == 0 {
		return
	}

	// Distribute resolvers round-robin among the clone's existing resolvers
	for i, resolver := range resolvers {
		if i < len(clone.Resolvers) {
			clone.Resolvers[i] = resolver
		} else {
			clone.Resolvers = append(clone.Resolvers, resolver)
		}
	}

	clone.AssignedResolvers = make(map[int]*Resolver)
	for i, r := range clone.Resolvers {
		clone.AssignedResolvers[i] = r
	}
}

// ExportData represents exported/importable configuration data
type ExportData struct {
	Profiles    []ProfileJSON     `json:"profiles"`
	Clones      []CloneJSON       `json:"clones"`
	Resolvers   []ResolverJSON    `json:"resolvers"`
	Configuration VPNConfiguration `json:"configuration"`
	ExportTime  string           `json:"export_time"`
}

// ExportProfile exports the current state for backup/restore
func ExportCurrentState(cm *CloneManager, config *VPNConfiguration) (ExportData, error) {
	pm := cm.Profiles

	// Collect profiles
	var profiles []ProfileJSON
	pm.Mu.RLock()
	for _, p := range pm.Profiles {
		var cloneIDs []string
		profileMu := p.Mu
		profileMu.Lock()
		for _, clone := range p.Clones {
			cloneIDs = append(cloneIDs, clone.ID)
		}
		profileMu.Unlock()

		pr, err := p.MarshalProfile()
		if err != nil {
			pm.Mu.RUnlock()
			return ExportData{}, err
		}
		profiles = append(profiles, pr)
	}
	pm.Mu.RUnlock()

	// Collect clones
	var clones []CloneJSON
	cm.Mu.RLock()
	for _, clone := range cm.Clones {
		cj, err := clone.MarshalClone()
		if err != nil {
			cm.Mu.RUnlock()
			return ExportData{}, err
		}
		clones = append(clones, cj)
	}
	cm.Mu.RUnlock()

	// Collect resolvers
	var resolvers []ResolverJSON
	cm.ResolverMu.RLock()
	for _, r := range cm.ResolverList {
		resolvers = append(resolvers, ResolverJSON{
			ID:        r.ID,
			Endpoint:  r.Endpoint,
			PublicKey: r.PublicKey,
			Enabled:   r.Enabled,
		})
	}
	cm.ResolverMu.RUnlock()

	exportTime := time.Now().Format(time.RFC3339)

	return ExportData{
		Profiles:    profiles,
		Clones:      clones,
		Resolvers:   resolvers,
		Configuration: *config,
		ExportTime:  exportTime,
	}, nil
}

// MarshalProfile marshals a profile to JSON
func (p *Profile) MarshalProfile() (ProfileJSON, error) {
	var cloneIDs []string
	p.Mu.RLock()
	for _, clone := range p.Clones {
		cloneIDs = append(cloneIDs, clone.ID)
	}
	p.Mu.RUnlock()

	return ProfileJSON{
		ID:        p.ID,
		Name:      p.Name,
		Domain:    p.Domain,
		PublicKey: p.PublicKey,
		SSHHost:   p.SSHHost,
		SSHUser:   p.SSHUser,
		SSHKey:    p.SSHKey,
		CreatedAt: p.CreatedAt.String(),
		CloneIDs:  cloneIDs,
	}, nil
}

// ImportState imports exported configuration state
func ImportState(cm *CloneManager, data ExportData) error {
	// Import profiles
	for _, p := range data.Profiles {
		profile := &Profile{
			ID:        p.ID,
			Name:      p.Name,
			Domain:    p.Domain,
			PublicKey: p.PublicKey,
			SSHHost:   p.SSHHost,
			SSHUser:   p.SSHUser,
			SSHKey:    p.SSHKey,
			CreatedAt: parseTime(p.CreatedAt),
		}
		profile.ID = p.ID
		profile.CreatedAt = parseTime(p.CreatedAt)

		// Assign clone IDs
		for _, cid := range p.CloneIDs {
			// Clones will be recreated on reconciliation
			profile.Clones = append(profile.Clones, &Clone{
				ID: cid,
			})
		}

		cm.Profiles.Profiles[profile.ID] = profile
	}

	// Import resolvers
	for _, r := range data.Resolvers {
		cm.AddResolver(r.Endpoint, r.PublicKey)
	}

	// Import clones
	for _, c := range data.Clones {
		raw, err := json.Marshal(c)
		if err != nil {
			continue
		}
		clone, err := UnmarshalCloneJSON(raw)
		if err != nil {
			continue
		}
		cm.Clones[clone.ID] = clone
	}

	// Re-reconcile profiles with clones
	cm.ReconcileClones()

	return nil
}

// DefaultLoadBalancingStrategy returns the default LB strategy
func DefaultLoadBalancingStrategy() LoadBalancingStrategy {
	return LBRoundRobin
}

// IsValidLBStrategy checks if a strategy string is valid
func IsValidLBStrategy(s string) bool {
	switch s {
	case "round_robin", "least_connections", "least_load", "latency_weighted", "failover":
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// Main entry point for gomobile bind
// ---------------------------------------------------------------------------

func main() {
	// This main function is used for gomobile bind to create the .aar
	// The actual Android integration happens in the Kotlin project
}