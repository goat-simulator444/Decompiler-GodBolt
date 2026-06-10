package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	redis "github.com/redis/go-redis/v9"
)

var (
	ErrShareStateInvalid     = errors.New("invalid share state")
	ErrShareStateTooLarge    = errors.New("share state too large")
	ErrShortlinkNotFound     = errors.New("shortlink not found")
	ErrShortlinkIDExhausted  = errors.New("unable to allocate shortlink id")
	validShortlinkIDPattern  = regexp.MustCompile(`^[0-9a-zA-Z]{4,64}$`)
	defaultShortlinkBannedID = loadDefaultBannedWords()
)

const (
	defaultShortlinkTTL            = 30 * 24 * time.Hour
	defaultShortlinkMinLength      = 6
	defaultShortlinkMaxLength      = 16
	defaultShortlinkMaxCodeBytes   = 1 * 1024 * 1024
	defaultShortlinkMaxPayloadSize = 10 * 1024 * 1024
	shortlinkMaxNonce              = 256
)

const (
	shortlinkBlobPrefix = "shortlink:blob:"
	shortlinkHashPrefix = "shortlink:hash:"
	shortlinkIDPrefix   = "shortlink:id:"
)

//go:embed shortlink_banned_words.json
var defaultBannedWordsJSON []byte

type ShareState struct {
	Version    int              `json:"v,omitempty"`
	Language   string           `json:"language"`
	Code       string           `json:"code"`
	Options    string           `json:"options,omitempty"`
	AsmFilters *ShareAsmFilters `json:"asmFilters,omitempty"`
}

type ShareAsmFilters struct {
	Directives bool `json:"directives"`
	Comments   bool `json:"comments"`
	Labels     bool `json:"labels"`
	Metadata   bool `json:"metadata"`
	Blank      bool `json:"blank"`
}

func (s *ShareState) Normalize() {
	if s.Version <= 0 {
		s.Version = 1
	}
	s.Language = strings.TrimSpace(s.Language)
	s.Options = strings.TrimSpace(s.Options)
	if s.AsmFilters == nil {
		s.AsmFilters = &ShareAsmFilters{
			Directives: true,
			Comments:   true,
			Labels:     false,
			Metadata:   true,
			Blank:      true,
		}
	}
}

func (s ShareState) Validate(maxCodeBytes int) error {
	if s.Language == "" || s.Code == "" {
		return fmt.Errorf("%w: language and code are required", ErrShareStateInvalid)
	}
	if len(s.Language) > 64 {
		return fmt.Errorf("%w: language too long", ErrShareStateInvalid)
	}
	if len(s.Options) > 4096 {
		return fmt.Errorf("%w: options too long", ErrShareStateInvalid)
	}
	if maxCodeBytes > 0 && len([]byte(s.Code)) > maxCodeBytes {
		return ErrShareStateTooLarge
	}
	return nil
}

type canonicalShareState struct {
	Version    int              `json:"v"`
	Language   string           `json:"language"`
	Options    string           `json:"options,omitempty"`
	AsmFilters *ShareAsmFilters `json:"asmFilters,omitempty"`
	Code       string           `json:"code"`
}

type RedisShortLinkConfig struct {
	Addr            string
	Password        string
	DB              int
	TTL             time.Duration
	MinIDLength     int
	MaxIDLength     int
	MaxCodeBytes    int
	MaxPayloadBytes int
}

type RedisShortLinkStore struct {
	client          *redis.Client
	ttl             time.Duration
	minIDLength     int
	maxIDLength     int
	maxCodeBytes    int
	maxPayloadBytes int
	bannedWords     []string
}

func NewRedisShortLinkStore(cfg RedisShortLinkConfig) (*RedisShortLinkStore, error) {
	if strings.TrimSpace(cfg.Addr) == "" {
		return nil, errors.New("redis address is required")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = defaultShortlinkTTL
	}
	if cfg.MinIDLength <= 0 {
		cfg.MinIDLength = defaultShortlinkMinLength
	}
	if cfg.MaxIDLength <= 0 {
		cfg.MaxIDLength = defaultShortlinkMaxLength
	}
	if cfg.MaxIDLength < cfg.MinIDLength {
		return nil, errors.New("max id length must be >= min id length")
	}
	if cfg.MaxCodeBytes <= 0 {
		cfg.MaxCodeBytes = defaultShortlinkMaxCodeBytes
	}
	if cfg.MaxPayloadBytes <= 0 {
		cfg.MaxPayloadBytes = defaultShortlinkMaxPayloadSize
	}

	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}

	return &RedisShortLinkStore{
		client:          client,
		ttl:             cfg.TTL,
		minIDLength:     cfg.MinIDLength,
		maxIDLength:     cfg.MaxIDLength,
		maxCodeBytes:    cfg.MaxCodeBytes,
		maxPayloadBytes: cfg.MaxPayloadBytes,
		bannedWords:     defaultShortlinkBannedID,
	}, nil
}

func (s *RedisShortLinkStore) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Close()
}

func (s *RedisShortLinkStore) Create(ctx context.Context, state ShareState) (string, error) {
	payload, hashHex, err := s.canonicalPayload(state)
	if err != nil {
		return "", err
	}

	hashKey := shortlinkHashPrefix + hashHex
	if existingID, err := s.client.Get(ctx, hashKey).Result(); err == nil {
		if validShortlinkIDPattern.MatchString(existingID) {
			return existingID, nil
		}
	} else if !errors.Is(err, redis.Nil) {
		return "", err
	}

	compressed, err := gzipPayload(payload)
	if err != nil {
		return "", err
	}
	if err := s.client.Set(ctx, shortlinkBlobPrefix+hashHex, compressed, s.ttl).Err(); err != nil {
		return "", err
	}

	id, err := s.allocateID(ctx, hashHex)
	if err != nil {
		return "", err
	}

	pipe := s.client.TxPipeline()
	pipe.Set(ctx, hashKey, id, s.ttl)
	pipe.Expire(ctx, shortlinkIDPrefix+id, s.ttl)
	_, err = pipe.Exec(ctx)
	if err != nil {
		return "", err
	}

	return id, nil
}

func (s *RedisShortLinkStore) Get(ctx context.Context, id string) (ShareState, error) {
	id = strings.TrimSpace(id)
	if !validShortlinkIDPattern.MatchString(id) {
		return ShareState{}, ErrShortlinkNotFound
	}

	hashHex, err := s.client.Get(ctx, shortlinkIDPrefix+id).Result()
	if errors.Is(err, redis.Nil) {
		return ShareState{}, ErrShortlinkNotFound
	}
	if err != nil {
		return ShareState{}, err
	}

	compressed, err := s.client.Get(ctx, shortlinkBlobPrefix+hashHex).Bytes()
	if errors.Is(err, redis.Nil) {
		return ShareState{}, ErrShortlinkNotFound
	}
	if err != nil {
		return ShareState{}, err
	}

	payload, err := gunzipPayload(compressed)
	if err != nil {
		return ShareState{}, err
	}

	var state ShareState
	if err := json.Unmarshal(payload, &state); err != nil {
		return ShareState{}, err
	}
	state.Normalize()
	if err := state.Validate(s.maxCodeBytes); err != nil {
		return ShareState{}, err
	}

	return state, nil
}

func (s *RedisShortLinkStore) canonicalPayload(state ShareState) ([]byte, string, error) {
	state.Normalize()
	if err := state.Validate(s.maxCodeBytes); err != nil {
		return nil, "", err
	}

	payload, err := json.Marshal(canonicalShareState{
		Version:    state.Version,
		Language:   state.Language,
		Options:    state.Options,
		AsmFilters: state.AsmFilters,
		Code:       state.Code,
	})
	if err != nil {
		return nil, "", err
	}

	if s.maxPayloadBytes > 0 && len(payload) > s.maxPayloadBytes {
		return nil, "", ErrShareStateTooLarge
	}

	return payload, sha256Hex(payload), nil
}

func (s *RedisShortLinkStore) allocateID(ctx context.Context, hashHex string) (string, error) {
	for nonce := 0; nonce < shortlinkMaxNonce; nonce++ {
		seed := hashHex
		if nonce > 0 {
			seed = fmt.Sprintf("%s:%d", hashHex, nonce)
		}
		digest := sha256Hex([]byte(seed))

		for length := s.minIDLength; length <= s.maxIDLength; length++ {
			candidate := digest[:length]
			if s.blockedID(candidate) {
				continue
			}

			idKey := shortlinkIDPrefix + candidate
			ok, err := s.client.SetNX(ctx, idKey, hashHex, s.ttl).Result()
			if err != nil {
				return "", err
			}
			if ok {
				return candidate, nil
			}

			existingHash, err := s.client.Get(ctx, idKey).Result()
			if errors.Is(err, redis.Nil) {
				continue
			}
			if err != nil {
				return "", err
			}
			if existingHash == hashHex {
				return candidate, nil
			}
		}
	}

	return "", ErrShortlinkIDExhausted
}

func (s *RedisShortLinkStore) blockedID(candidate string) bool {
	lower := strings.ToLower(candidate)
	for _, word := range s.bannedWords {
		if word != "" && strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func gzipPayload(payload []byte) ([]byte, error) {
	buf := bytes.NewBuffer(make([]byte, 0, len(payload)/2))
	gz := gzip.NewWriter(buf)
	if _, err := gz.Write(payload); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gunzipPayload(compressed []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	data, err := io.ReadAll(gz)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func loadDefaultBannedWords() []string {
	var words []string
	if err := json.Unmarshal(defaultBannedWordsJSON, &words); err != nil {
		return []string{"xxx"}
	}
	out := make([]string, 0, len(words))
	for _, word := range words {
		trimmed := strings.TrimSpace(strings.ToLower(word))
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return []string{"xxx"}
	}
	return out
}
