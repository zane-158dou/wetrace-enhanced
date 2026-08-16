# Offline Voice Complete Export Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Export WeChat conversations with every original voice message playable and an offline-generated transcript displayed beside it.

**Architecture:** Bundle the official sherpa-onnx Windows x64 offline recognizer and the quantized Qwen3-ASR 0.6B multilingual model as external runtime assets. WeTrace converts decoded voice media to 16 kHz mono WAV with bundled FFmpeg, invokes the recognizer locally, caches transcript results in `wetrace.db`, and exports both audio and transcript. The browser starts a background export job and polls real progress before downloading the final archive.

**Tech Stack:** Go, Gin, React/TypeScript, FFmpeg, sherpa-onnx, Qwen3-ASR ONNX, SQLite.

---

### Task 1: Runtime asset validation

**Files:**
- Create runtime directory: release `asr/`
- Test: official recognizer executable and model files

1. Download the signed/checksummed Windows x64 sherpa-onnx release asset.
2. Download and verify the official quantized Qwen3-ASR 0.6B model archive.
3. Extract only the recognizer runtime, `model.int8.onnx`, and `tokens.txt`.
4. Convert a known audio sample with FFmpeg and run one transcription.
5. Record runtime paths without embedding the 226 MB model into the Go executable.

### Task 2: Offline transcription provider

**Files:**
- Modify: `internal/tts/client.go`
- Create: `internal/tts/local.go`
- Test: `internal/tts/local_test.go`

1. Add a local provider that writes input audio to a private temporary directory.
2. Convert input to 16 kHz mono WAV using bundled FFmpeg.
3. invoke sherpa-onnx with explicit executable, model, token, and thread arguments.
4. Parse recognizer output as UTF-8, remove model metadata tags, and return transcript text.
5. Always remove temporary audio files; return actionable errors for missing runtime assets.

### Task 3: Job-based batch transcription and export

**Files:**
- Modify: `web/api/handler_media.go`
- Modify: `web/route.go`
- Create: `web/api/handler_voice_export_job.go`
- Test: `web/api/handler_voice_export_job_test.go`

1. Create a job with talker, export format, and date range.
2. Count voice messages and distinguish WeChat-transcribed, cached, pending, and failed items.
3. Transcribe pending items with bounded concurrency and persist results after every message.
4. Expose job status containing phase, current, total, success, failed, and downloadable result.
5. Keep original audio even when transcription fails.

### Task 4: Transcript-aware exports

**Files:**
- Modify: `web/export/template/index.html`
- Modify: `web/export/service.go`
- Modify: `internal/model/message.go`
- Test: export package tests

1. Render the audio player and transcript in the HTML voice bubble.
2. Add an explicit `自动转写` source label.
3. Include transcript text in CSV and TXT while retaining the media reference.
4. Package original MP3 files in HTML ZIP output.
5. Represent failed transcription as `未识别（原始语音已保留）`.

### Task 5: Browser workflow

**Files:**
- Modify: `ui/src/api/media.ts`
- Modify: `ui/src/views/Chat.tsx`
- Create: `ui/src/components/chat/CompleteVoiceExportDialog.tsx`

1. Add `完整导出` beside the existing export command.
2. Show voice counts before starting.
3. Poll job status and show real progress, phase, successes, and failures.
4. Download the completed archive automatically.
5. Allow closing the dialog without cancelling the server job.

### Task 6: Distribution and verification

**Files:**
- Modify: share package `使用说明.txt`
- Rebuild: `wetrace-patched.exe`
- Rebuild: `WeTrace增强版-分享包.zip`

1. Run Go unit tests for the new local provider and exporter behavior.
2. Build the React production bundle and Go executable.
3. Test one real conversation with voice messages end to end.
4. Inspect exported HTML for playable audio and visible transcript text.
5. Rebuild the share ZIP with ASR runtime/model and without `.env`, `data`, or user media.
6. Run a final ZIP privacy scan and record its SHA-256.
