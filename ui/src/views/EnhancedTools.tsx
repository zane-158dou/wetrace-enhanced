import { useEffect, useMemo, useState } from "react"
import { useNavigate, useSearchParams } from "react-router-dom"
import {
  Archive,
  BarChart3,
  CheckCircle2,
  Clock,
  Download,
  FileArchive,
  GalleryHorizontalEnd,
  ImageIcon,
  Loader2,
  MessageSquare,
  Search,
  Settings,
  ShieldCheck,
  Sparkles,
  Wrench,
} from "lucide-react"
import { toast } from "sonner"
import { chatlogApi } from "@/api/chatlog"
import { mediaApi, systemApi } from "@/api"
import { useSessions } from "@/hooks/useSession"
import type { Message } from "@/types"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { ScrollArea } from "@/components/ui/scroll-area"

type StatusInfo = {
  store_initialized?: boolean
  config?: {
    wechat_path?: string
    wechat_db_src_path?: string
    wechat_db_key?: string
    image_key?: string
    xor_key?: string
  }
}

type ImageStats = {
  total?: number
}

export default function EnhancedTools() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { data: sessions = [] } = useSessions()
  const [status, setStatus] = useState<StatusInfo | null>(null)
  const [imageStats, setImageStats] = useState<ImageStats | null>(null)
  const [cacheStatus, setCacheStatus] = useState<any>(null)
  const [selectedTalker, setSelectedTalker] = useState("")
  const [sessionQuery, setSessionQuery] = useState("")
  const [loading, setLoading] = useState(false)
  const [analysisLoading, setAnalysisLoading] = useState(false)
  const [analysis, setAnalysis] = useState<SessionAnalysis | null>(null)

  const selectedSession = sessions.find((session) => session.talker === selectedTalker)

  const filteredSessions = useMemo(() => {
    const query = sessionQuery.trim().toLowerCase()
    if (!query) return sessions.slice(0, 80)
    return sessions
      .filter((session) =>
        [session.name, session.talker, session.lastMessage?.content]
          .filter(Boolean)
          .join(" ")
          .toLowerCase()
          .includes(query)
      )
      .slice(0, 80)
  }, [sessions, sessionQuery])

  useEffect(() => {
    refreshStatus()
  }, [])

  useEffect(() => {
    if (!cacheStatus?.isRunning) return
    const timer = window.setInterval(() => {
      refreshStatus(false)
    }, 2500)
    return () => window.clearInterval(timer)
  }, [cacheStatus?.isRunning])

  useEffect(() => {
    const talker = searchParams.get("talker")
    if (talker) setSelectedTalker(talker)
  }, [searchParams])

  const refreshStatus = async (showToast = true) => {
    if (showToast) setLoading(true)
    try {
      const [systemStatus, images, cache] = await Promise.all([
        systemApi.getStatus(),
        mediaApi.getImageList({ limit: 1, offset: 0 }),
        mediaApi.getCacheStatus(),
      ])
      setStatus(systemStatus as StatusInfo)
      setImageStats(images)
      setCacheStatus(cache)
      if (showToast) toast.success("增强工具状态已刷新")
    } catch (error) {
      console.error(error)
      if (showToast) toast.error("刷新状态失败")
    } finally {
      if (showToast) setLoading(false)
    }
  }

  const startImageCache = async () => {
    try {
      await mediaApi.startCache("all")
      toast.success("全量图片预加载已启动")
      refreshStatus(false)
    } catch (error) {
      console.error(error)
      toast.error("启动图片预加载失败")
    }
  }

  const startSessionImageCache = async () => {
    if (!selectedSession) return
    try {
      await mediaApi.startCache("session", selectedSession.talker)
      toast.success("本会话图片预加载已启动")
      refreshStatus(false)
    } catch (error) {
      console.error(error)
      toast.error("启动失败")
    }
  }

  const exportSelected = (format: "html" | "csv" | "txt" | "json" | "forensic") => {
    if (!selectedSession) {
      toast.error("请先选择一个会话")
      return
    }
    const talker = encodeURIComponent(selectedSession.talker)
    const name = encodeURIComponent(selectedSession.name || selectedSession.talker)
    if (format === "json") {
      window.open(`/api/v1/messages?talker_id=${talker}&limit=1000000`, "_blank")
      return
    }
    if (format === "forensic") {
      window.open(`/api/v1/export/forensic?talker=${talker}&name=${name}`, "_blank")
      return
    }
    const formatParam = format === "html" ? "" : `&format=${format}`
    window.open(`/api/v1/export/chat?talker=${talker}&name=${name}${formatParam}`, "_blank")
  }

  const analyzeSelected = async () => {
    if (!selectedSession) {
      toast.error("请先选择一个会话")
      return
    }
    setAnalysisLoading(true)
    try {
      const messages = await chatlogApi.getSessionMessages(
        selectedSession.talker,
        "2000-01-01~2099-12-31",
        100000,
        0
      )
      setAnalysis(buildSessionAnalysis(messages))
      toast.success("会话增强分析已生成")
    } catch (error) {
      console.error(error)
      toast.error("生成会话增强分析失败")
    } finally {
      setAnalysisLoading(false)
    }
  }

  const config = status?.config || {}
  const cacheTotal = Number(cacheStatus?.total || 0)
  const cacheProcessed = Number(cacheStatus?.processed || 0)
  const cachePercent = cacheTotal > 0 ? Math.min(100, Math.round((cacheProcessed / cacheTotal) * 100)) : 0

  return (
    <ScrollArea className="h-full">
      <div className="max-w-6xl mx-auto p-6 space-y-6 pb-20">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">增强工具</h2>
            <p className="text-sm text-muted-foreground mt-1">
              集中放置常用导出、诊断、图片预加载和快速入口。复杂本地打包功能仍可使用桌面增强启动器。
            </p>
          </div>
          <Button onClick={() => refreshStatus()} disabled={loading} className="gap-2">
            {loading ? <Loader2 className="w-4 h-4 animate-spin" /> : <Wrench className="w-4 h-4" />}
            刷新状态
          </Button>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
          <MetricCard title="数据库状态" value={status?.store_initialized ? "已初始化" : "未初始化"} />
          <MetricCard title="DB Key" value={config.wechat_db_key ? "已配置" : "未配置"} />
          <MetricCard title="图片 Key" value={config.image_key ? "已配置" : "未配置"} />
          <MetricCard title="图片数量" value={String(imageStats?.total ?? "-")} />
        </div>

        <Card>
          <CardHeader>
            <CardTitle className="text-lg flex items-center gap-2">
              <ShieldCheck className="w-5 h-5" />
              系统配置概览
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            <ConfigRow label="微信程序" value={config.wechat_path || "未配置"} />
            <ConfigRow label="数据目录" value={config.wechat_db_src_path || "未配置"} />
            <ConfigRow label="图片缓存任务" value={cacheStatus?.isRunning ? `运行中 ${cacheStatus.processed}/${cacheStatus.total}` : "未运行"} />
            {cacheStatus?.isRunning && (
              <div className="pt-2 space-y-1">
                <div className="h-2 rounded-full bg-muted overflow-hidden">
                  <div className="h-full bg-primary transition-all" style={{ width: `${cachePercent}%` }} />
                </div>
                <div className="text-xs text-muted-foreground">
                  图片预加载进度 {cachePercent}% ，页面会自动刷新任务状态。
                </div>
              </div>
            )}
          </CardContent>
        </Card>

        <div className="grid grid-cols-1 lg:grid-cols-[1.1fr_.9fr] gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-lg flex items-center gap-2">
                <Download className="w-5 h-5" />
                快速导出会话
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <Input
                placeholder="搜索联系人、群聊、wxid"
                value={sessionQuery}
                onChange={(event) => setSessionQuery(event.target.value)}
              />
              <select
                className="w-full h-10 rounded-md border border-input bg-background px-3 text-sm"
                value={selectedTalker}
                onChange={(event) => setSelectedTalker(event.target.value)}
              >
                <option value="">选择一个会话</option>
                {filteredSessions.map((session) => (
                  <option key={session.talker} value={session.talker}>
                    {session.name} | {session.talker}
                  </option>
                ))}
              </select>
              <div className="grid grid-cols-2 md:grid-cols-5 gap-2">
                <Button variant="outline" onClick={() => exportSelected("html")}>HTML</Button>
                <Button variant="outline" onClick={() => exportSelected("csv")}>CSV</Button>
                <Button variant="outline" onClick={() => exportSelected("txt")}>TXT</Button>
                <Button variant="outline" onClick={() => exportSelected("json")}>JSON</Button>
                <Button variant="outline" onClick={() => exportSelected("forensic")}>法证包</Button>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                <Button className="gap-2" onClick={analyzeSelected} disabled={analysisLoading}>
                  {analysisLoading ? <Loader2 className="w-4 h-4 animate-spin" /> : <Sparkles className="w-4 h-4" />}
                  生成网页内增强分析
                </Button>
                <Button
                  variant="outline"
                  className="gap-2"
                  onClick={() => selectedSession && navigate(`/chat?talker=${encodeURIComponent(selectedSession.talker)}`)}
                  disabled={!selectedSession}
                >
                  <MessageSquare className="w-4 h-4" />
                  打开聊天
                </Button>
                <Button
                  variant="outline"
                  className="gap-2"
                  onClick={startSessionImageCache}
                  disabled={!selectedSession}
                >
                  <ImageIcon className="w-4 h-4" />
                  预加载本会话图片
                </Button>
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-lg flex items-center gap-2">
                <ImageIcon className="w-5 h-5" />
                图片工具
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <Button className="w-full gap-2" onClick={startImageCache}>
                <GalleryHorizontalEnd className="w-4 h-4" />
                启动全量图片预加载
              </Button>
              <Button className="w-full gap-2" variant="outline" onClick={() => navigate("/gallery")}>
                <ImageIcon className="w-4 h-4" />
                打开图片页
              </Button>
            </CardContent>
          </Card>
        </div>

        {analysis && (
          <SessionAnalysisPanel analysis={analysis} />
        )}

        <Card>
          <CardHeader>
            <CardTitle className="text-lg flex items-center gap-2">
              <Archive className="w-5 h-5" />
              常用入口
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
              <QuickButton icon={MessageSquare} label="聊天" onClick={() => navigate("/chat")} />
              <QuickButton icon={Search} label="全局搜索" onClick={() => navigate("/search")} />
              <QuickButton icon={BarChart3} label="分析报告" onClick={() => navigate("/report")} />
              <QuickButton icon={Settings} label="设置" onClick={() => navigate("/settings")} />
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-lg flex items-center gap-2">
              <FileArchive className="w-5 h-5" />
              桌面增强启动器功能
            </CardTitle>
          </CardHeader>
          <CardContent className="text-sm text-muted-foreground space-y-2">
            <p>导出中心、联系人卡片、时间线、重点摘录、ZIP 打包、SHA256 清单、空间占用报告这些本地文件整理功能，仍由桌面增强启动器负责。</p>
            <p>本网页不能直接启动本机 EXE；请打开：E:\\Windows\\Codex\\wechat_chat_extractor\\dist\\WeTrace增强启动器.exe</p>
          </CardContent>
        </Card>
      </div>
    </ScrollArea>
  )
}

type SessionAnalysis = {
  total: number
  self: number
  other: number
  firstTime: string
  lastTime: string
  activeDays: number
  busiestDays: Array<[string, number]>
  quietGaps: Array<{ days: number; from: string; to: string }>
  hourly: Array<[string, number]>
  topWords: Array<[string, number]>
}

function buildSessionAnalysis(messages: Message[]): SessionAnalysis {
  const sorted = [...messages].sort((a, b) => (a.createTime || 0) - (b.createTime || 0))
  const daily = new Map<string, number>()
  const hourly = new Map<string, number>()
  const words = new Map<string, number>()
  let self = 0
  let other = 0
  const dated: Date[] = []

  for (const msg of sorted) {
    if (msg.isSelf) self += 1
    else other += 1
    const date = msg.time ? new Date(msg.time) : null
    if (date && !Number.isNaN(date.getTime())) {
      dated.push(date)
      const day = date.toISOString().slice(0, 10)
      const hour = String(date.getHours()).padStart(2, "0") + ":00"
      daily.set(day, (daily.get(day) || 0) + 1)
      hourly.set(hour, (hourly.get(hour) || 0) + 1)
    }
    const content = String(msg.content || "")
    const tokens = content.match(/[\u4e00-\u9fff]{2,}|[A-Za-z0-9_]{3,}/g) || []
    for (const token of tokens) {
      if (["http", "https", "quot", "wxid"].includes(token)) continue
      words.set(token, (words.get(token) || 0) + 1)
    }
  }

  const quietGaps: SessionAnalysis["quietGaps"] = []
  for (let index = 1; index < dated.length; index += 1) {
    const prev = dated[index - 1]
    const next = dated[index]
    const days = Math.floor((next.getTime() - prev.getTime()) / 86400000)
    if (days >= 7) {
      quietGaps.push({
        days,
        from: prev.toISOString().slice(0, 10),
        to: next.toISOString().slice(0, 10),
      })
    }
  }

  return {
    total: messages.length,
    self,
    other,
    firstTime: dated[0]?.toLocaleString() || "-",
    lastTime: dated[dated.length - 1]?.toLocaleString() || "-",
    activeDays: daily.size,
    busiestDays: [...daily.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10),
    quietGaps: quietGaps.sort((a, b) => b.days - a.days).slice(0, 10),
    hourly: [...hourly.entries()].sort((a, b) => a[0].localeCompare(b[0])),
    topWords: [...words.entries()].sort((a, b) => b[1] - a[1]).slice(0, 20),
  }
}

function SessionAnalysisPanel({ analysis }: { analysis: SessionAnalysis }) {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
        <MetricCard title="消息数" value={String(analysis.total)} />
        <MetricCard title="我发送" value={String(analysis.self)} />
        <MetricCard title="对方发送" value={String(analysis.other)} />
        <MetricCard title="活跃天数" value={String(analysis.activeDays)} />
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="text-lg flex items-center gap-2">
            <Clock className="w-5 h-5" />
            时间线预览
          </CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-4 text-sm">
          <ConfigRow label="第一条" value={analysis.firstTime} />
          <ConfigRow label="最后一条" value={analysis.lastTime} />
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <TableCard title="最活跃日期" rows={analysis.busiestDays.map(([day, count]) => [day, `${count} 条`])} />
        <TableCard title="长期断聊间隔" rows={analysis.quietGaps.map((gap) => [`${gap.days} 天`, `${gap.from} -> ${gap.to}`])} />
        <TableCard title="小时分布" rows={analysis.hourly.map(([hour, count]) => [hour, `${count} 条`])} />
        <TableCard title="高频词" rows={analysis.topWords.map(([word, count]) => [word, `${count} 次`])} />
      </div>
    </div>
  )
}

function TableCard({ title, rows }: { title: string; rows: Array<[string, string]> }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-lg">{title}</CardTitle>
      </CardHeader>
      <CardContent>
        <div className="space-y-2 text-sm">
          {rows.length === 0 && <div className="text-muted-foreground">暂无数据</div>}
          {rows.map(([label, value]) => (
            <div key={`${label}-${value}`} className="flex items-center justify-between gap-4 border-b border-border/60 pb-2">
              <span className="break-all">{label}</span>
              <span className="text-muted-foreground whitespace-nowrap">{value}</span>
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  )
}

function MetricCard({ title, value }: { title: string; value: string }) {
  return (
    <Card>
      <CardContent className="p-4">
        <div className="text-xs text-muted-foreground">{title}</div>
        <div className="text-xl font-semibold mt-1 flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 text-primary" />
          {value}
        </div>
      </CardContent>
    </Card>
  )
}

function ConfigRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid grid-cols-[96px_1fr] gap-3">
      <span className="text-muted-foreground">{label}</span>
      <span className="break-all">{value}</span>
    </div>
  )
}

function QuickButton({
  icon: Icon,
  label,
  onClick,
}: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  onClick: () => void
}) {
  return (
    <Button variant="outline" className="h-16 flex-col gap-1" onClick={onClick}>
      <Icon className="w-5 h-5" />
      <span>{label}</span>
    </Button>
  )
}
