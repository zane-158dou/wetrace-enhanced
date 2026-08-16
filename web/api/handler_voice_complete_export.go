package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/afumu/wetrace/internal/model"
	"github.com/afumu/wetrace/internal/transcribe"
	"github.com/afumu/wetrace/internal/tts"
	"github.com/afumu/wetrace/pkg/util"
	"github.com/afumu/wetrace/store/types"
	"github.com/afumu/wetrace/web/transport"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

type VoiceCompleteExportJob struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	Phase          string `json:"phase"`
	Progress       int    `json:"progress"`
	TotalVoices    int    `json:"totalVoices"`
	Current        int    `json:"current"`
	ExistingText   int    `json:"existingText"`
	Transcribed    int    `json:"transcribed"`
	Failed         int    `json:"failed"`
	Message        string `json:"message"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"createdAt"`
	ResultPath     string `json:"-"`
	ResultFileName string `json:"-"`
}

type voiceCompleteExportRequest struct {
	Talker    string `json:"talker"`
	Name      string `json:"name"`
	TimeRange string `json:"timeRange"`
}

type voiceWork struct {
	ID string
}

func (a *API) StartVoiceCompleteExport(c *gin.Context) {
	if a.TTS == nil {
		transport.BadRequest(c, "离线语音识别组件不可用，请检查 asr 和 ffmepg 目录")
		return
	}

	var req voiceCompleteExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		transport.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	req.Talker = strings.TrimSpace(req.Talker)
	if req.Talker == "" {
		transport.BadRequest(c, "talker 参数是必需的")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = req.Talker
	}

	job := &VoiceCompleteExportJob{
		ID:        newVoiceExportID(),
		Status:    "running",
		Phase:     "preparing",
		Progress:  1,
		Message:   "正在扫描聊天记录中的语音...",
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	a.voiceExportMu.Lock()
	a.voiceExportJobs[job.ID] = job
	a.voiceExportMu.Unlock()

	go a.runVoiceCompleteExport(job.ID, req)
	transport.SendSuccess(c, a.voiceExportSnapshot(job.ID))
}

func (a *API) GetVoiceCompleteExport(c *gin.Context) {
	job := a.voiceExportSnapshot(c.Param("id"))
	if job == nil {
		transport.NotFound(c, "导出任务不存在")
		return
	}
	transport.SendSuccess(c, job)
}

func (a *API) DownloadVoiceCompleteExport(c *gin.Context) {
	job := a.voiceExportSnapshot(c.Param("id"))
	if job == nil {
		transport.NotFound(c, "导出任务不存在")
		return
	}
	if job.Status != "completed" || job.ResultPath == "" {
		transport.BadRequest(c, "导出文件尚未生成")
		return
	}
	if _, err := os.Stat(job.ResultPath); err != nil {
		transport.NotFound(c, "导出文件不存在")
		return
	}
	c.Header("Content-Type", "application/zip")
	c.FileAttachment(job.ResultPath, job.ResultFileName)
}

func (a *API) runVoiceCompleteExport(jobID string, req voiceCompleteExportRequest) {
	start, end, ok := util.TimeRangeOf(req.TimeRange)
	if !ok {
		start = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		end = time.Now().Add(24 * time.Hour)
	}

	ctx := context.Background()
	messages, err := a.Store.GetMessages(ctx, types.MessageQuery{
		Talker: req.Talker, StartTime: start, EndTime: end, Limit: 1000000,
	})
	if err != nil {
		a.failVoiceExport(jobID, "读取聊天记录失败: "+err.Error())
		return
	}

	pending := make([]voiceWork, 0)
	total := 0
	existing := 0
	for _, message := range messages {
		if message == nil || message.Type != model.MessageTypeVoice || message.Contents == nil {
			continue
		}
		voiceID, _ := message.Contents["voice"].(string)
		if voiceID == "" {
			continue
		}
		total++
		voiceText, _ := message.Contents["voiceText"].(string)
		if strings.TrimSpace(voiceText) != "" {
			existing++
			continue
		}
		pending = append(pending, voiceWork{ID: voiceID})
	}

	a.updateVoiceExport(jobID, func(job *VoiceCompleteExportJob) {
		job.TotalVoices = total
		job.ExistingText = existing
		job.Current = existing
		job.Progress = progressForVoiceExport(existing, total)
		job.Phase = "transcribing"
		job.Message = fmt.Sprintf("发现 %d 条语音，%d 条已有文字", total, existing)
	})

	cache := a.voiceCache()
	const chunkSize = 24
	for chunkStart := 0; chunkStart < len(pending); chunkStart += chunkSize {
		chunkEnd := min(chunkStart+chunkSize, len(pending))
		works := pending[chunkStart:chunkEnd]
		inputs := make([]tts.AudioInput, 0, len(works))
		for _, work := range works {
			mediaInfo, mediaErr := a.Store.GetMedia(ctx, "voice", work.ID)
			if mediaErr != nil {
				a.recordVoiceExportFailure(jobID, total)
				continue
			}
			prepared := a.Media.Prepare(mediaInfo, false)
			if prepared.Error != nil || len(prepared.Content) == 0 {
				a.recordVoiceExportFailure(jobID, total)
				continue
			}
			inputs = append(inputs, tts.AudioInput{ID: work.ID, Data: prepared.Content, Filename: "voice.mp3"})
		}

		for _, result := range a.TTS.TranscribeBatch(inputs) {
			if result.Err != nil || strings.TrimSpace(result.Text) == "" {
				log.Warn().Err(result.Err).Str("voice", result.ID).Msg("offline voice transcription failed")
				a.recordVoiceExportFailure(jobID, total)
				continue
			}
			if cache != nil {
				if putErr := cache.Put(result.ID, result.Text, "qwen3-asr"); putErr != nil {
					log.Warn().Err(putErr).Str("voice", result.ID).Msg("write transcript cache failed")
				}
			}
			a.updateVoiceExport(jobID, func(job *VoiceCompleteExportJob) {
				job.Current++
				job.Transcribed++
				job.Progress = progressForVoiceExport(job.Current, total)
				job.Message = fmt.Sprintf("正在离线识别语音 %d/%d", job.Current, total)
			})
		}
	}

	a.updateVoiceExport(jobID, func(job *VoiceCompleteExportJob) {
		job.Phase = "exporting"
		job.Progress = 92
		job.Message = "正在打包聊天网页、原始语音和转写文字..."
	})

	data, err := a.Export.ExportChat(ctx, req.Talker, req.Name, start, end)
	if err != nil {
		a.failVoiceExport(jobID, "生成完整聊天记录失败: "+err.Error())
		return
	}
	exportDir := filepath.Join(a.Conf.DataDir, "complete_exports")
	if err := os.MkdirAll(exportDir, 0755); err != nil {
		a.failVoiceExport(jobID, "创建导出目录失败: "+err.Error())
		return
	}
	resultPath := filepath.Join(exportDir, jobID+".zip")
	if err := os.WriteFile(resultPath, data, 0600); err != nil {
		a.failVoiceExport(jobID, "保存导出文件失败: "+err.Error())
		return
	}

	fileName := fmt.Sprintf("完整聊天记录_%s_%s.zip", sanitizeExportName(req.Name), time.Now().Format("20060102"))
	a.updateVoiceExport(jobID, func(job *VoiceCompleteExportJob) {
		job.Status = "completed"
		job.Phase = "completed"
		job.Progress = 100
		job.Message = fmt.Sprintf("完整导出完成：%d 条语音已有文字，%d 条识别失败", job.ExistingText+job.Transcribed, job.Failed)
		job.ResultPath = resultPath
		job.ResultFileName = fileName
		job.DownloadURL = "/api/v1/export/complete/" + job.ID + "/download"
	})
}

func (a *API) voiceCache() *transcribe.Cache {
	if holder, ok := a.Store.(interface{ VoiceCache() *transcribe.Cache }); ok {
		return holder.VoiceCache()
	}
	return nil
}

func (a *API) recordVoiceExportFailure(jobID string, total int) {
	a.updateVoiceExport(jobID, func(job *VoiceCompleteExportJob) {
		job.Current++
		job.Failed++
		job.Progress = progressForVoiceExport(job.Current, total)
		job.Message = fmt.Sprintf("正在离线识别语音 %d/%d", job.Current, total)
	})
}

func progressForVoiceExport(current, total int) int {
	if total <= 0 {
		return 90
	}
	return min(90, 5+current*85/total)
}

func (a *API) updateVoiceExport(id string, update func(*VoiceCompleteExportJob)) {
	a.voiceExportMu.Lock()
	defer a.voiceExportMu.Unlock()
	if job := a.voiceExportJobs[id]; job != nil {
		update(job)
	}
}

func (a *API) voiceExportSnapshot(id string) *VoiceCompleteExportJob {
	a.voiceExportMu.RLock()
	defer a.voiceExportMu.RUnlock()
	job := a.voiceExportJobs[id]
	if job == nil {
		return nil
	}
	copy := *job
	return &copy
}

func (a *API) failVoiceExport(id, message string) {
	a.updateVoiceExport(id, func(job *VoiceCompleteExportJob) {
		job.Status = "failed"
		job.Phase = "failed"
		job.Error = message
		job.Message = message
	})
}

func newVoiceExportID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err == nil {
		return hex.EncodeToString(buffer)
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func sanitizeExportName(name string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	name = strings.TrimSpace(replacer.Replace(name))
	if name == "" {
		return "聊天记录"
	}
	runes := []rune(name)
	if len(runes) > 50 {
		name = string(runes[:50])
	}
	return name
}
