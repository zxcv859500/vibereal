package studioapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const instanceOpenRequestLimit = 4096

type instanceOpenRequest struct {
	Path string `json:"path"`
}

type instanceOpenServer struct {
	server   *http.Server
	dataDir  string
	token    string
	requests chan string
}

func startInstanceOpenServer(dataDir string) (*instanceOpenServer, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("프로젝트 열기 전달 주소를 만들지 못했습니다: %w", err)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("프로젝트 열기 전달 토큰을 만들지 못했습니다: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	openURL := "http://" + listener.Addr().String() + "/open"
	requests := make(chan string, 8)
	handoff := &instanceOpenServer{dataDir: dataDir, token: token, requests: requests}
	mux := http.NewServeMux()
	mux.HandleFunc("/open", handoff.handleOpen)
	handoff.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       4 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	if err := writeJSONFile(filepath.Join(dataDir, "instance.json"), instance{OpenURL: openURL, OpenToken: token}); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("프로젝트 열기 전달 정보를 저장하지 못했습니다: %w", err)
	}
	go func() { _ = handoff.server.Serve(listener) }()
	return handoff, nil
}

func (s *instanceOpenServer) handleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/open" {
		failure(w, http.StatusNotFound, errors.New("요청한 전달 경로를 찾을 수 없습니다."))
		return
	}
	provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(provided) != len(s.token) || subtle.ConstantTimeCompare([]byte(provided), []byte(s.token)) != 1 {
		failure(w, http.StatusUnauthorized, errors.New("프로젝트 열기 전달 권한이 없습니다."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, instanceOpenRequestLimit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request instanceOpenRequest
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Path == "" ||
		!strings.EqualFold(filepath.Ext(request.Path), ".vibereal") {
		failure(w, http.StatusBadRequest, errors.New("열 프로젝트 파일을 읽을 수 없습니다."))
		return
	}
	path, err := filepath.Abs(request.Path)
	if err != nil {
		failure(w, http.StatusBadRequest, errors.New("열 프로젝트 경로가 올바르지 않습니다."))
		return
	}
	select {
	case s.requests <- filepath.Clean(path):
		reply(w, http.StatusAccepted, map[string]bool{"accepted": true})
	default:
		failure(w, http.StatusServiceUnavailable, errors.New("편집기가 열기 요청을 처리 중입니다. 잠시 후 다시 시도하세요."))
	}
}

func (s *instanceOpenServer) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := s.server.Shutdown(ctx)
	info, readErr := readInstanceInfo(filepath.Join(s.dataDir, "instance.json"))
	if readErr == nil && info.OpenToken == s.token {
		if removeErr := os.Remove(filepath.Join(s.dataDir, "instance.json")); err == nil {
			err = removeErr
		}
	}
	return err
}

func readInstanceInfo(path string) (instance, error) {
	var info instance
	entry, err := os.Lstat(path)
	if err != nil {
		return info, err
	}
	if !entry.Mode().IsRegular() || entry.Size() <= 0 || entry.Size() > instanceOpenRequestLimit {
		return info, errors.New("실행 중인 앱 정보 파일이 올바르지 않습니다.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, err
	}
	return info, nil
}

func forwardProjectOpen(dataDir, projectPath string) error {
	if projectPath == "" || !strings.EqualFold(filepath.Ext(projectPath), ".vibereal") {
		return errors.New("프로젝트 파일 확장자가 .vibereal이 아닙니다.")
	}
	info, err := readInstanceInfo(filepath.Join(dataDir, "instance.json"))
	if err != nil {
		return errors.New("실행 중인 편집기의 전달 주소를 찾을 수 없습니다.")
	}
	endpoint, err := url.Parse(info.OpenURL)
	if err != nil || endpoint.Scheme != "http" || endpoint.User != nil || endpoint.Path != "/open" || endpoint.RawQuery != "" || endpoint.Fragment != "" || info.OpenToken == "" {
		return errors.New("실행 중인 편집기의 전달 주소가 올바르지 않습니다.")
	}
	host, _, err := net.SplitHostPort(endpoint.Host)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || !ip.IsLoopback() {
		return errors.New("프로젝트 열기 전달 주소는 이 컴퓨터 안에서만 사용할 수 있습니다.")
	}
	secret, err := base64.RawURLEncoding.DecodeString(info.OpenToken)
	if err != nil || len(secret) != 32 {
		return errors.New("실행 중인 편집기의 전달 토큰이 올바르지 않습니다.")
	}
	absolute, err := filepath.Abs(projectPath)
	if err != nil {
		return err
	}
	body, err := json.Marshal(instanceOpenRequest{Path: filepath.Clean(absolute)})
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, endpoint.String(), strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+info.OpenToken)
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("실행 중인 편집기가 요청을 받지 못했습니다.")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		return fmt.Errorf("실행 중인 편집기가 프로젝트 요청을 받지 않았습니다 (HTTP %d)", response.StatusCode)
	}
	return nil
}
