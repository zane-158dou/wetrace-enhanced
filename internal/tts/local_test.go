package tts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverLocalConfig(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "asr", "bin", "sherpa-onnx-offline.exe"),
		filepath.Join(root, "asr", "qwen3", "conv_frontend.onnx"),
		filepath.Join(root, "asr", "qwen3", "encoder.int8.onnx"),
		filepath.Join(root, "asr", "qwen3", "decoder.int8.onnx"),
		filepath.Join(root, "ffmepg", "ffmpeg.exe"),
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	tokenizer := filepath.Join(root, "asr", "qwen3", "tokenizer")
	if err := os.MkdirAll(tokenizer, 0755); err != nil {
		t.Fatal(err)
	}

	config, err := DiscoverLocalConfig(root)
	if err != nil {
		t.Fatalf("DiscoverLocalConfig returned error: %v", err)
	}
	if config.Encoder != paths[2] || config.Tokenizer != tokenizer || config.FFmpeg != paths[4] {
		t.Fatalf("unexpected config: %#v", config)
	}
}

func TestTranscribeBatchWithoutRuntime(t *testing.T) {
	client := &Client{}
	results := client.TranscribeBatch([]AudioInput{{ID: "voice-1", Data: []byte("bad")}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected one failed result, got %#v", results)
	}
}
