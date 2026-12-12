import Foundation
import SwiftUI

struct UsageSnapshot: Equatable {
    let statusItemTitle: String
    let statusItemAccessibilityLabel: String
    let title: String
    let summaryLine: String
    let lastRefreshLabel: String
    let nextRefreshLabel: String
    let autoRefreshLabel: String
    let providers: [ProviderCard]

    static let placeholder = UsageSnapshot(
        statusItemTitle: "oct",
        statusItemAccessibilityLabel: "oct usage loading",
        title: "One Click AI Tools",
        summaryLine: "Loading usage…",
        lastRefreshLabel: "-",
        nextRefreshLabel: "pending",
        autoRefreshLabel: "Auto refresh: every 1m",
        providers: [
            ProviderCard(name: "codex", status: .loading, metrics: [], message: "Waiting for first refresh"),
            ProviderCard(name: "claude-code", status: .loading, metrics: [], message: "Refresh timer starts after launch"),
            ProviderCard(name: "commandcode", status: .loading, metrics: [], message: "Billing API usage loads after refresh"),
        ]
    )

    static func error(message: String, refreshInterval: TimeInterval = 60) -> UsageSnapshot {
        UsageSnapshot(
            statusItemTitle: "oct",
            statusItemAccessibilityLabel: "oct usage refresh failed",
            title: "One Click AI Tools",
            summaryLine: "Refresh failed",
            lastRefreshLabel: "-",
            nextRefreshLabel: "pending",
            autoRefreshLabel: "Auto refresh: every \(DurationFormatter.label(for: refreshInterval))",
            providers: [
                ProviderCard(name: "oct", status: .error, metrics: [], message: message),
            ]
        )
    }

    /// True while the popover is still showing the launch placeholder and no
    /// real refresh has landed yet. Computed rather than stored so the
    /// placeholder stays a plain fixed value (and Codable/Equatable untouched).
    var isPlaceholder: Bool {
        self == Self.placeholder
    }
}

struct ProviderCard: Equatable, Identifiable {
    let id: String
    let name: String
    let plan: String
    let status: ProviderStatus
    let metrics: [UsageMetric]
    /// Unused rate-limit reset credits reported by the provider, nil when
    /// the provider has no such concept — drives the "( 🎁 N )" badge.
    let resetCredits: Int?
    let resetCreditTarget: String?
    let resetCreditDetails: [ResetCreditDetail]
    let resetCreditsCachedAt: Date?
    let authRequired: Bool
    let message: String?

    init(
        name: String,
        plan: String = "unknown",
        status: ProviderStatus,
        metrics: [UsageMetric],
        resetCredits: Int? = nil,
        resetCreditTarget: String? = nil,
        resetCreditDetails: [ResetCreditDetail] = [],
        resetCreditsCachedAt: Date? = nil,
        authRequired: Bool = false,
        message: String?
    ) {
        self.id = name
        self.name = name
        self.plan = plan
        self.status = status
        self.metrics = metrics
        self.resetCredits = resetCredits
        self.resetCreditTarget = resetCreditTarget
        self.resetCreditDetails = resetCreditDetails
        self.resetCreditsCachedAt = resetCreditsCachedAt
        self.authRequired = authRequired
        self.message = message
    }

    var resetCreditBadgeLabel: String? {
        if let resetCredits {
            return resetCreditsCachedAt == nil ? "\(resetCredits)" : "~\(resetCredits)"
        }
        return name == "claude-code" && !authRequired && status != .loading ? "?" : nil
    }

    var resetCreditCacheNotice: String? {
        resetCreditsCachedAt.map { "Last checked: \($0.formatted(date: .abbreviated, time: .shortened))" }
    }

    var compactLabel: String {
        let provider = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if provider.contains("claude") {
            return "C"
        }
        if provider.contains("commandcode") || provider.contains("command code") {
            return "D"
        }
        if provider.contains("codex") || provider.contains("openai") {
            return "X"
        }
        if provider.contains("antigravity") || provider.contains("gemini") || provider == "agy" {
            return "G"
        }
        if provider.contains("cursor") {
            return "R"
        }
        if provider.contains("copilot") || provider.contains("github") {
            return "P"
        }
        if provider.contains("opencode") {
            return "O"
        }
        return provider.first.map { String($0).uppercased() } ?? "?"
    }

    // metrics[0] is already resolved for the configured usage display mode
    // (see UsageSnapshot.visibleMetrics), so this only reformats it as a
    // rounded compact percentage -- it must NOT re-invert used/remaining, or
    // "remaining" mode would double-invert back to a used value while still
    // labeled "remaining" (the exact bug this file fixes).
    // compactMetric is the one pill the status-item title summarizes. Codex
    // prefers its weekly window, mirroring internal/usage compactUsageMetric
    // (labels 7d, 5h for codex), while the popover card shows every window.
    var compactMetric: UsageMetric? {
        let provider = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if provider.contains("codex"), let weekly = metrics.first(where: { $0.label == "7d" }) {
            return weekly
        }
        return metrics.first
    }

    var compactMetricValue: String {
        guard let metric = compactMetric else {
            return "?"
        }
        if let percent = metric.percent {
            return "\(Int(percent.rounded()))%"
        }
        let raw = metric.value
            .replacingOccurrences(of: "% left", with: "")
            .replacingOccurrences(of: "%", with: "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard let value = Double(raw) else {
            return "?"
        }
        return "\(Int(value.rounded()))%"
    }

    var compactAccessibilityLabel: String {
        guard let metric = compactMetric else {
            return "\(name) usage unavailable"
        }
        return "\(name) \(metric.label) \(metric.value)"
    }

    func accentColor(useProviderAccentColors: Bool) -> Color {
        guard useProviderAccentColors else {
            return .primary
        }

        switch name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "claude-code":
            return Color(red: 0.93, green: 0.56, blue: 0.31)
        case "commandcode":
            return Color(red: 0.38, green: 0.65, blue: 0.98)
        case "codex":
            return Color(red: 0.36, green: 0.71, blue: 0.98)
        case "antigravity":
            return Color(red: 0.58, green: 0.49, blue: 0.96)
        case "copilot":
            return Color(red: 0.40, green: 0.85, blue: 0.73)
        case "cursor":
            return Color(red: 0.99, green: 0.66, blue: 0.25)
        case "opencode":
            return Color(red: 0.97, green: 0.44, blue: 0.60)
        default:
            return .accentColor
        }
    }

}

struct UsageMetric: Equatable {
    let label: String
    let value: String
    /// Displayed percentage (0...100) driving the pill's bar width; nil for
    /// non-percent buckets (request counts), which render as text-only pills.
    var percent: Double?
    /// Formatted time until the window resets, nil when the provider does
    /// not publish a reset time for this bucket.
    var resetsIn: String?

    init(label: String, value: String, percent: Double? = nil, resetsIn: String? = nil) {
        self.label = label
        self.value = value
        self.percent = percent
        self.resetsIn = resetsIn
    }
}

enum ProviderStatus: String, Decodable, Equatable {
    case ok
    case warn
    case error
    case loading

    var badgeLabel: String {
        rawValue.uppercased()
    }

    var tint: Color {
        switch self {
        case .ok:
            return Color(nsColor: .systemGreen)
        case .warn:
            return Color(nsColor: .systemOrange)
        case .error:
            return Color(nsColor: .systemRed)
        case .loading:
            return Color(nsColor: .systemGray)
        }
    }

    var softBackground: Color {
        tint.opacity(0.14)
    }
}

struct UsageResponse: Decodable, Equatable {
    struct Summary: Decodable, Equatable {
        let total: Int
        let ok: Int
        let warn: Int
        let error: Int

        init(total: Int, ok: Int, warn: Int, error: Int) {
            self.total = total
            self.ok = ok
            self.warn = warn
            self.error = error
        }

        init(from decoder: Decoder) throws {
            // A newer CLI may restructure or drop individual counts; missing
            // counts read as zero so the popover keeps rendering instead of
            // failing the whole response decode.
            let container = try decoder.container(keyedBy: CodingKeys.self)
            self.init(
                total: try container.decodeIfPresent(Int.self, forKey: .total) ?? 0,
                ok: try container.decodeIfPresent(Int.self, forKey: .ok) ?? 0,
                warn: try container.decodeIfPresent(Int.self, forKey: .warn) ?? 0,
                error: try container.decodeIfPresent(Int.self, forKey: .error) ?? 0
            )
        }

        enum CodingKeys: String, CodingKey {
            case total, ok, warn, error
        }
    }

    struct Result: Decodable, Equatable {
        let provider: String
        let plan: String?
        let status: String
        let used: String
        let authRequired: Bool
        let unit: String
        let buckets: [String: String]?
        let bucketResets: [String: String]?
        /// Unused rate-limit reset credits; nil when unavailable.
        let resetCredits: Int?
        let resetCreditTarget: String?
        let resetCreditDetails: [ResetCreditDetail]
        let resetCreditsCachedAt: String?
        let message: String?

        init(from decoder: Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            // provider is the card's identity and stays required; everything
            // else degrades the way the CLI already renders a missing value
            // ("n/a" used reads as warn, an empty unit hides bucket bars, an
            // empty status classifies neutral) rather than failing the whole
            // response decode in the "new CLI, old helper" window.
            provider = try container.decode(String.self, forKey: .provider)
            plan = try container.decodeIfPresent(String.self, forKey: .plan)
            status = try container.decodeIfPresent(String.self, forKey: .status) ?? ""
            authRequired = try container.decodeIfPresent(Bool.self, forKey: .authRequired) ?? false
            used = try container.decodeIfPresent(String.self, forKey: .used) ?? "n/a"
            unit = try container.decodeIfPresent(String.self, forKey: .unit) ?? ""
            buckets = try container.decodeIfPresent([String: String].self, forKey: .buckets)
            bucketResets = try container.decodeIfPresent([String: String].self, forKey: .bucketResets)
            resetCredits = try container.decodeIfPresent(Int.self, forKey: .resetCredits)
            resetCreditTarget = try container.decodeIfPresent(String.self, forKey: .resetCreditTarget)
            resetCreditDetails = try container.decodeIfPresent([ResetCreditDetail].self, forKey: .resetCreditDetails) ?? []
            resetCreditsCachedAt = try container.decodeIfPresent(String.self, forKey: .resetCreditsCachedAt)
            message = try container.decodeIfPresent(String.self, forKey: .message)
        }

        enum CodingKeys: String, CodingKey {
            case provider
            case plan
            case status
            case authRequired = "auth_required"
            case used
            case unit
            case buckets
            case bucketResets = "bucket_resets"
            case resetCredits = "reset_credits"
            case resetCreditTarget = "reset_credit_target"
            case resetCreditDetails = "reset_credit_details"
            case resetCreditsCachedAt = "reset_credits_cached_at"
            case message
        }
    }

    let summary: Summary
    let results: [Result]
}

extension UsageSnapshot {
    static func from(
        response: UsageResponse,
        refreshDate: Date,
        refreshInterval: TimeInterval,
        titleMode: MenubarTitleMode = .oct,
        timeZone: TimeZone = .autoupdatingCurrent,
        now: Date = Date()
    ) -> UsageSnapshot {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.timeZone = timeZone
        formatter.dateFormat = "HH:mm:ss"

        let providers = response.results.map { result in
            ProviderCard(
                name: result.provider,
                plan: normalizedPlan(result.plan),
                status: effectiveStatus(for: result),
                metrics: visibleMetrics(for: result.provider, unit: result.unit, buckets: result.buckets, resets: result.bucketResets, now: now),
                resetCredits: result.resetCredits,
                resetCreditTarget: result.resetCreditTarget,
                resetCreditDetails: result.resetCreditDetails,
                resetCreditsCachedAt: ResetCountdown.parseResetTime(result.resetCreditsCachedAt),
                authRequired: result.authRequired,
                message: composedMessage(for: result)
            )
        }
        let summary = projectedSummary(for: providers)
        let status = aggregateStatus(summary: summary)
        let statusItem = statusItemPresentation(for: status, providers: providers, titleMode: titleMode)
        return UsageSnapshot(
            statusItemTitle: statusItem.title,
            statusItemAccessibilityLabel: statusItem.accessibilityLabel,
            title: "One Click AI Tools",
            summaryLine: "\(summary.total) providers · \(summary.ok) ok · \(summary.warn) warn · \(summary.error) error",
            lastRefreshLabel: formatter.string(from: refreshDate),
            nextRefreshLabel: formatter.string(from: refreshDate.addingTimeInterval(refreshInterval)),
            autoRefreshLabel: "Auto refresh: every \(DurationFormatter.label(for: refreshInterval))",
            providers: providers
        )
    }

    private static func aggregateStatus(summary: UsageResponse.Summary) -> ProviderStatus {
        if summary.error > 0 {
            return .error
        }
        if summary.warn > 0 {
            return .warn
        }
        return .ok
    }

    private static func projectedSummary(for providers: [ProviderCard]) -> UsageResponse.Summary {
        UsageResponse.Summary(
            total: providers.count,
            ok: providers.filter { $0.status == .ok }.count,
            warn: providers.filter { $0.status == .warn }.count,
            error: providers.filter { $0.status == .error }.count
        )
    }

    private static func statusItemPresentation(
        for status: ProviderStatus,
        providers: [ProviderCard],
        titleMode: MenubarTitleMode
    ) -> (title: String, accessibilityLabel: String) {
        guard titleMode == .compact else {
            return ("oct", "oct usage \(status.rawValue)")
        }
        let parts = providers.map { "\($0.compactLabel)-\($0.compactMetricValue)" }
        let title = parts.joined(separator: " ").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty else {
            return ("oct", "oct usage unavailable")
        }
        let accessibilityParts = providers.map(\.compactAccessibilityLabel)
        return (title, "Remaining usage: \(accessibilityParts.joined(separator: ", "))")
    }

    private static func classifyStatus(_ raw: String) -> String {
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "", "ok":
            return "ok"
        case "warn":
            return "warn"
        case "loading":
            return "loading"
        default:
            return "error"
        }
    }

    private static func effectiveStatus(for result: UsageResponse.Result) -> ProviderStatus {
        if result.authRequired {
            return .warn
        }
        let normalized = classifyStatus(result.status)
        guard normalized == "ok" else {
            return ProviderStatus(rawValue: normalized) ?? .error
        }

        let used = result.used.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if used.isEmpty || used == "n/a" {
            return .warn
        }

        let message = result.message?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        if hasNoDataSignal(message) || hasPartialSignal(message) {
            return .warn
        }

        return .ok
    }

    private static func hasNoDataSignal(_ message: String) -> Bool {
        message.hasPrefix("no data:") ||
        message.hasPrefix("no ") ||
        message.contains("not found") ||
        message.contains("no configured") ||
        message.contains("no usage metrics")
    }

    private static func hasPartialSignal(_ message: String) -> Bool {
        message.hasPrefix("partial:") || message.contains("partial data")
    }

    // visibleMetrics resolves each bucket's remaining value here, once, so
    // every consumer (the popover card strip and the compact status-item
    // title, via ProviderCard.compactMetricValue) reads an already-correct
    // number instead of re-deriving used/remaining itself. That mirrors
    // internal/usage.BucketValue on the Go side -- see AGENTS.md.
    private static func visibleMetrics(
        for provider: String,
        unit: String?,
        buckets: [String: String]?,
        resets: [String: String]?,
        now: Date
    ) -> [UsageMetric] {
        guard let buckets else {
            return []
        }

        let isPercent = (unit ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "percent"

        // Codex used to be weekly-only, so its 5h bucket was hidden whenever 7d
        // existed; the backend reports a 5h primary window again (Go maps it
        // since cc6a706), so every provider shows all of its time windows.
        let timeLabels = ["5h", "7d", "1m"]

        var timeMetrics: [UsageMetric] = timeLabels.compactMap { label in
            guard let raw = visibleMetricValue(buckets[label]) else {
                return nil
            }
            return metric(label: label, raw: raw, isPercent: isPercent, reset: resets?[label], now: now)
        }
        // Model-scoped weekly windows ("7d:Fable") sit right after the
        // all-models 7d pill, labeled by model, mirroring Go's
        // ScopedWeeklyBucketKeys.
        let scopedPrefix = "7d:"
        let scopedKeys = buckets.keys.filter { $0.hasPrefix(scopedPrefix) && $0.count > scopedPrefix.count }.sorted()
        let scopedMetrics: [UsageMetric] = scopedKeys.compactMap { key in
            guard let raw = visibleMetricValue(buckets[key]) else {
                return nil
            }
            return metric(label: String(key.dropFirst(scopedPrefix.count)), raw: raw, isPercent: isPercent, reset: resets?[key], now: now)
        }
        if !scopedMetrics.isEmpty {
            let insertAt = (timeMetrics.firstIndex { $0.label == "7d" }).map { $0 + 1 } ?? timeMetrics.firstIndex { $0.label == "1m" } ?? timeMetrics.endIndex
            timeMetrics.insert(contentsOf: scopedMetrics, at: insertAt)
        }
        if !timeMetrics.isEmpty {
            return timeMetrics
        }

        // No 5h/7d/1m bucket present: fall back to a single pre-computed
        // percentage bucket ("quota", e.g. Copilot) or per-model buckets
        // ("model:x", e.g. Antigravity/Gemini), mirroring the Go usage
        // table's fallback so the popover doesn't render zero metrics for
        // providers that don't key their buckets by time window.
        if let quota = visibleMetricValue(buckets["quota"]) {
            return [metric(label: "quota", raw: quota, isPercent: true, reset: resets?["quota"], now: now)]
        }

        let modelKeys = buckets.keys.filter { $0.hasPrefix("model:") }.sorted()
        return modelKeys.compactMap { key in
            guard let raw = visibleMetricValue(buckets[key]) else {
                return nil
            }
            let label = String(key.dropFirst("model:".count))
            return metric(label: label.isEmpty ? "model" : label, raw: raw, isPercent: isPercent, reset: resets?[key], now: now)
        }
    }

    // metric resolves one bucket into a pill: `value` is the remaining text
    // shown next to the bar ("94.0%", or the untouched value for non-percent
    // buckets), `percent` drives the bar width, and `resetsIn` is the
    // formatted reset countdown when the provider publishes a reset time.
    // The used -> remaining inversion mirrors internal/usage.BucketValue on
    // the Go side -- see AGENTS.md.
    private static func metric(label: String, raw: String, isPercent: Bool, reset: String?, now: Date) -> UsageMetric {
        let countdown = ResetCountdown.label(until: reset, now: now)
        guard isPercent else {
            return UsageMetric(label: label, value: raw, resetsIn: countdown)
        }
        guard let used = Double(raw) else {
            return UsageMetric(label: label, value: raw + "%", resetsIn: countdown)
        }
        let remaining = Self.roundedPercent(min(max(100 - used, 0), 100))
        return UsageMetric(label: label, value: String(format: "%.1f%%", remaining), percent: remaining, resetsIn: countdown)
    }

    /// Percent is stored at the same one-decimal precision the pill text
    /// displays ("%.1f") so Equatable comparisons don't trip over float
    /// noise like 100 - 73.3 == 26.700000000000003.
    private static func roundedPercent(_ value: Double) -> Double {
        (value * 10).rounded() / 10
    }

    private static func visibleMetricValue(_ raw: String?) -> String? {
        let value = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if value.isEmpty || value == "-" || value.lowercased() == "n/a" || value.lowercased() == "unavailable" {
            return nil
        }
        return value
    }

    private static func composedMessage(for result: UsageResponse.Result) -> String? {
        let trimmedMessage = result.message?.trimmingCharacters(in: .whitespacesAndNewlines)
        if let trimmedMessage, !trimmedMessage.isEmpty {
            return trimmedMessage
        }
        return nil
    }

    private static func normalizedPlan(_ raw: String?) -> String {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmed.isEmpty ? "unknown" : trimmed
    }

}

enum DurationFormatter {
    static func label(for interval: TimeInterval) -> String {
        let totalSeconds = max(Int(interval.rounded()), 1)
        let minutes = totalSeconds / 60
        let seconds = totalSeconds % 60
        if minutes > 0 && seconds > 0 {
            return "\(minutes)m\(seconds)s"
        }
        if minutes > 0 {
            return "\(minutes)m"
        }
        return "\(seconds)s"
    }
}

// ResetCountdown formats the time remaining until a usage window resets,
// mirroring internal/usage.compactDuration and parseBucketResetTime on the
// Go side: the two most significant non-zero units ("2d 4h" / "3h 12m" /
// "5m" / "<1m"), parsed from RFC3339 timestamps or unix epoch
// seconds/milliseconds. Expired or unparseable resets yield nil so the pill
// simply omits the countdown.
enum ResetCountdown {
    static func label(until raw: String?, now: Date) -> String? {
        guard let date = parseResetTime(raw) else {
            return nil
        }
        return text(for: date.timeIntervalSince(now))
    }

    static func text(for remaining: TimeInterval) -> String? {
        guard remaining > 0 else {
            return nil
        }
        let minutes = Int((remaining / 60).rounded(.down))
        if minutes < 1 {
            return "<1m"
        }
        let days = minutes / (24 * 60)
        let hours = (minutes % (24 * 60)) / 60
        let mins = minutes % 60
        if days > 0 && hours > 0 {
            return "\(days)d \(hours)h"
        }
        if days > 0 {
            return "\(days)d"
        }
        if hours > 0 && mins > 0 {
            return "\(hours)h \(mins)m"
        }
        if hours > 0 {
            return "\(hours)h"
        }
        return "\(mins)m"
    }

    static func parseResetTime(_ raw: String?) -> Date? {
        guard let raw = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        // Unix epoch seconds or milliseconds (threshold mirrors Go's
        // parseBucketResetTime); scientific notation is rejected to keep
        // parity with Go's integer-only parse.
        if let sec = Double(raw), sec > 0, !raw.lowercased().contains("e") {
            if sec > 10_000_000_000 {
                return Date(timeIntervalSince1970: sec / 1000)
            }
            return Date(timeIntervalSince1970: sec)
        }
        let withFractions = ISO8601DateFormatter()
        withFractions.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = withFractions.date(from: raw) {
            return date
        }
        let plain = ISO8601DateFormatter()
        return plain.date(from: raw)
    }
}
