package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type LocalConfig struct {
	Executable   string
	ConvFrontend string
	Encoder      string
	Decoder      string
	Tokenizer    string
	FFmpeg       string
	Threads      int
}

type AudioInput struct {
	ID       string
	Data     []byte
	Filename string
}

type Transcription struct {
	ID   string
	Text string
	Err  error
}

func DiscoverLocalConfig(root string) (*LocalConfig, error) {
	var roots []string
	if root != "" {
		roots = append(roots, root)
	}
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(executable))
	}

	seen := map[string]bool{}
	for _, candidate := range roots {
		candidate, _ = filepath.Abs(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		config := &LocalConfig{
			Executable:   filepath.Join(candidate, "asr", "bin", "sherpa-onnx-offline.exe"),
			ConvFrontend: filepath.Join(candidate, "asr", "qwen3", "conv_frontend.onnx"),
			Encoder:      filepath.Join(candidate, "asr", "qwen3", "encoder.int8.onnx"),
			Decoder:      filepath.Join(candidate, "asr", "qwen3", "decoder.int8.onnx"),
			Tokenizer:    filepath.Join(candidate, "asr", "qwen3", "tokenizer"),
			FFmpeg:       filepath.Join(candidate, "ffmepg", "ffmpeg.exe"),
			Threads:      min(max(runtime.NumCPU()/2, 1), 4),
		}
		if config.valid() {
			return config, nil
		}
	}
	return nil, errors.New("offline ASR runtime not found (expected asr/bin, asr/qwen3 and ffmepg beside WeTrace)")
}

func (c *LocalConfig) valid() bool {
	for _, path := range []string{c.Executable, c.ConvFrontend, c.Encoder, c.Decoder, c.FFmpeg} {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return false
		}
	}
	if info, err := os.Stat(c.Tokenizer); err != nil || !info.IsDir() {
		return false
	}
	return true
}

func (c *Client) TranscribeBatch(inputs []AudioInput) []Transcription {
	results := make([]Transcription, len(inputs))
	for i, input := range inputs {
		results[i].ID = input.ID
	}
	if len(inputs) == 0 {
		return results
	}
	if c != nil && c.Local == nil {
		for i, input := range inputs {
			results[i].Text, results[i].Err = c.Transcribe(input.Data, input.Filename)
		}
		return results
	}
	if c == nil || c.Local == nil || !c.Local.valid() {
		err := errors.New("offline ASR runtime is unavailable")
		for i := range results {
			results[i].Err = err
		}
		return results
	}

	tempDir, err := os.MkdirTemp("", "wetrace-asr-")
	if err != nil {
		for i := range results {
			results[i].Err = fmt.Errorf("create ASR temp dir: %w", err)
		}
		return results
	}
	defer os.RemoveAll(tempDir)

	type preparedInput struct {
		resultIndex int
		wavPath     string
	}
	prepared := make([]preparedInput, 0, len(inputs))
	for i, input := range inputs {
		ext := strings.ToLower(filepath.Ext(input.Filename))
		if ext == "" || len(ext) > 8 {
			ext = ".mp3"
		}
		sourcePath := filepath.Join(tempDir, fmt.Sprintf("source-%04d%s", i, ext))
		wavPath := filepath.Join(tempDir, fmt.Sprintf("voice-%04d.wav", i))
		if err := os.WriteFile(sourcePath, input.Data, 0600); err != nil {
			results[i].Err = fmt.Errorf("write temporary audio: %w", err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		cmd := exec.CommandContext(ctx, c.Local.FFmpeg,
			"-y", "-hide_banner", "-loglevel", "error", "-i", sourcePath,
			"-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wavPath,
		)
		output, convertErr := cmd.CombinedOutput()
		cancel()
		if convertErr != nil {
			results[i].Err = fmt.Errorf("convert voice to WAV: %w: %s", convertErr, strings.TrimSpace(string(output)))
			continue
		}
		prepared = append(prepared, preparedInput{resultIndex: i, wavPath: wavPath})
	}

	if len(prepared) == 0 {
		return results
	}

	args := []string{
		"--qwen3-asr-conv-frontend=" + c.Local.ConvFrontend,
		"--qwen3-asr-encoder=" + c.Local.Encoder,
		"--qwen3-asr-decoder=" + c.Local.Decoder,
		"--qwen3-asr-tokenizer=" + c.Local.Tokenizer,
		"--qwen3-asr-max-new-tokens=256",
		fmt.Sprintf("--num-threads=%d", c.Local.Threads),
		"--debug=false",
	}
	for _, item := range prepared {
		args = append(args, item.wavPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Local.Executable, args...)
	cmd.Dir = filepath.Dir(c.Local.Executable)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, runErr := cmd.Output()
	if runErr != nil {
		err := fmt.Errorf("run offline recognizer: %w: %s", runErr, tail(stderr.String(), 600))
		for _, item := range prepared {
			results[item.resultIndex].Err = err
		}
		return results
	}

	decoder := json.NewDecoder(bytes.NewReader(stdout))
	for _, item := range prepared {
		var decoded struct {
			Text string `json:"text"`
		}
		if err := decoder.Decode(&decoded); err != nil {
			if errors.Is(err, io.EOF) {
				results[item.resultIndex].Err = errors.New("offline recognizer returned fewer results than inputs")
			} else {
				results[item.resultIndex].Err = fmt.Errorf("decode offline transcript: %w", err)
			}
			continue
		}
		decoded.Text = strings.TrimSpace(decoded.Text)
		if decoded.Text == "" {
			results[item.resultIndex].Err = errors.New("no speech recognized")
			continue
		}
		results[item.resultIndex].Text = decoded.Text
	}
	return results
}

func tail(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[len(value)-limit:]
}
