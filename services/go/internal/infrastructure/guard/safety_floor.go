package guard

import (
	"path/filepath"
	"regexp"
	"strings"
)

const (
	HardFloorSpamThreshold = 12.0
	HardFloorAIPhishScore  = 0.92
)

var dangerousExtensions = map[string]bool{
	".apk": true, ".exe": true, ".bat": true, ".cmd": true, ".com": true,
	".scr": true, ".pif": true, ".msi": true, ".vbs": true, ".vbe": true,
	".js": true, ".jse": true, ".wsf": true, ".ps1": true, ".hta": true,
	".jar": true, ".lnk": true, ".iso": true, ".img": true, ".dll": true,
	".cpl": true, ".reg": true, ".sh": true, ".elf": true,
}

var dangerousMIMETypes = []string{
	"application/vnd.android.package-archive",
	"application/x-msdownload",
	"application/x-msdos-program",
	"application/x-dosexec",
	"application/x-executable",
	"application/x-sh",
	"application/x-bat",
}

var (
	scriptBlockRe    = regexp.MustCompile(`(?is)<\s*(script|iframe|object|embed|applet)\b[^>]*>.*?<\s*/\s*(script|iframe|object|embed|applet)\s*>`)
	scriptTagOpenRe  = regexp.MustCompile(`(?is)<\s*(script|iframe|object|embed|applet)\b[^>]*>`)
	inlineEventRe    = regexp.MustCompile(`(?i)\bon[a-z]{2,20}\s*=`)
	jsProtoRe        = regexp.MustCompile(`(?i)(javascript|vbscript)\s*:|data\s*:\s*text/html`)
	threatURLPattern = regexp.MustCompile(`(?i)https?://[^\s"'<>]*(bca-verifikasi|bri-tarif|mandiri-update|bni-verifikasi|login-verify|tarif-baru|cek-resi-paket)[^\s"'<>]*`)
)

// EvaluateHardSafetyFloor runs deterministic, zero-network security checks that MUST NEVER be bypassed,
// even when external Guard services are unreachable or a workspace enables monitor_only mode.
func EvaluateHardSafetyFloor(req EvaluateRequest) (GuardVerdict, bool) {
	var symbols []GuardSymbol
	var spamBoost float64
	var aiFloor float64
	malwareDetected := false
	threatURLHits := 0
	triggerLayer := ""
	threatCategory := "clean"

	// 1. Executable / Malware Attachment Floor (including double-extension spoofing e.g. invoice.pdf.apk)
	for _, att := range req.Attachments {
		fname := strings.ToLower(strings.TrimSpace(att.Filename))
		ext := strings.ToLower(filepath.Ext(fname))
		ct := strings.ToLower(strings.TrimSpace(att.ContentType))

		isBadMIME := false
		for _, dm := range dangerousMIMETypes {
			if strings.Contains(ct, dm) {
				isBadMIME = true
				break
			}
		}
		if dangerousExtensions[ext] || isBadMIME {
			malwareDetected = true
			spamBoost += 14.0
			triggerLayer = "L3_hard_safety_floor"
			threatCategory = "malware_attachment"
			symbols = append(symbols, GuardSymbol{
				Layer: "L3",
				Name:  "HARD_FLOOR_EXECUTABLE_ATTACHMENT",
				Score: 14.0,
				Fix:   "Remove executable/archive attachment (" + att.Filename + "). Executable binaries are unconditionally blocked.",
			})
		}
	}

	combinedLower := strings.ToLower(req.From + "\n" + req.Subject + "\n" + req.Text + "\n" + req.HTML)

	// 2. Active Script / XSS Injection in HTML body
	if req.HTML != "" && (scriptTagOpenRe.MatchString(req.HTML) || jsProtoRe.MatchString(req.HTML) || inlineEventRe.MatchString(req.HTML)) {
		spamBoost += 12.5
		if triggerLayer == "" {
			triggerLayer = "L3_hard_safety_floor"
		}
		if threatCategory == "clean" {
			threatCategory = "active_script_payload"
		}
		symbols = append(symbols, GuardSymbol{
			Layer: "L3",
			Name:  "HARD_FLOOR_ACTIVE_SCRIPT_HTML",
			Score: 12.5,
			Fix:   "Remove <script>, <iframe>, javascript: URLs, and inline event handlers from HTML content.",
		})
	}

	// 3. Known Phishing / Lookalike Bank Lure URLs
	if matches := threatURLPattern.FindAllString(combinedLower, -1); len(matches) > 0 {
		threatURLHits += len(matches)
		spamBoost += 12.5
		aiFloor = 0.95
		triggerLayer = "L3_hard_safety_floor"
		threatCategory = "phishing_threat_url"
		symbols = append(symbols, GuardSymbol{
			Layer: "L3",
			Name:  "HARD_FLOOR_THREAT_URL",
			Score: 12.5,
			Fix:   "Remove lookalike/credential-harvesting URLs and link only to your authenticated domain.",
		})
	}

	// 4. High-Confidence Indonesian Banking / APK Scam Lures (L4 deterministic floor)
	hasBankRef := strings.Contains(combinedLower, "bca") ||
		strings.Contains(combinedLower, "bri") ||
		strings.Contains(combinedLower, "mandiri") ||
		strings.Contains(combinedLower, "bni")
	hasScamLure := strings.Contains(combinedLower, "perubahan tarif") ||
		strings.Contains(combinedLower, "tarif transfer") ||
		strings.Contains(combinedLower, "rekening anda terblokir") ||
		strings.Contains(combinedLower, "cek_resi") ||
		strings.Contains(combinedLower, ".apk")
	hasSuspiciousSender := strings.Contains(strings.ToLower(req.From), ".xyz") ||
		strings.Contains(strings.ToLower(req.From), ".top") ||
		strings.Contains(strings.ToLower(req.From), ".tk") ||
		malwareDetected

	if hasBankRef && hasScamLure && hasSuspiciousSender {
		if aiFloor < 0.96 {
			aiFloor = 0.96
		}
		spamBoost += 12.0
		if triggerLayer == "" {
			triggerLayer = "L4_hard_safety_floor"
		}
		threatCategory = "id_bank_apk_phishing"
		symbols = append(symbols, GuardSymbol{
			Layer: "L4",
			Name:  "HARD_FLOOR_ID_BANK_PHISHING",
			Score: 12.0,
			Fix:   "High-confidence banking/APK impersonation lure blocked unconditionally by Send-It Safety Floor.",
		})
	}

	if !malwareDetected && threatURLHits == 0 && spamBoost < HardFloorSpamThreshold && aiFloor < HardFloorAIPhishScore {
		return GuardVerdict{}, false
	}

	return GuardVerdict{
		Verdict:             "block",
		EffectiveMode:       "hard_safety_floor",
		TriggerLayer:        triggerLayer,
		DeliverabilityScore: 0,
		Grade:               "F",
		SpamScore:           spamBoost,
		SpamThreshold:       5.0,
		AIPhishScore:        aiFloor,
		AIThreatCategory:    threatCategory,
		MalwareDetected:     malwareDetected,
		ThreatURLHits:       threatURLHits,
		TriggeredSymbols:    symbols,
	}, true
}

// IsHardFloorBlock returns true when a GuardVerdict violates Send-It's unbypassable Hard Safety Floor.
func IsHardFloorBlock(v GuardVerdict) bool {
	if v.MalwareDetected || v.ThreatURLHits > 0 {
		return true
	}
	if v.SpamScore >= HardFloorSpamThreshold || v.AIPhishScore >= HardFloorAIPhishScore {
		return true
	}
	if strings.EqualFold(v.EffectiveMode, "hard_safety_floor") {
		return true
	}
	for _, sym := range v.TriggeredSymbols {
		if strings.HasPrefix(strings.ToUpper(sym.Name), "HARD_FLOOR_") {
			return true
		}
	}
	return false
}

// EnforceSafetyFloor merges deterministic in-process Hard Safety Floor checks with any engine verdict,
// ensuring neither monitor_only mode nor partial engine responses can ever downgrade a hard block.
func EnforceSafetyFloor(req EvaluateRequest, v GuardVerdict) GuardVerdict {
	floorVerdict, triggered := EvaluateHardSafetyFloor(req)
	if triggered {
		v.MalwareDetected = v.MalwareDetected || floorVerdict.MalwareDetected
		if floorVerdict.ThreatURLHits > v.ThreatURLHits {
			v.ThreatURLHits = floorVerdict.ThreatURLHits
		}
		if floorVerdict.SpamScore > v.SpamScore {
			v.SpamScore = floorVerdict.SpamScore
		}
		if floorVerdict.AIPhishScore > v.AIPhishScore {
			v.AIPhishScore = floorVerdict.AIPhishScore
		}
		if v.AIThreatCategory == "" || v.AIThreatCategory == "clean" {
			v.AIThreatCategory = floorVerdict.AIThreatCategory
		}
		existing := make(map[string]bool, len(v.TriggeredSymbols))
		for _, s := range v.TriggeredSymbols {
			existing[s.Name] = true
		}
		for _, s := range floorVerdict.TriggeredSymbols {
			if !existing[s.Name] {
				v.TriggeredSymbols = append(v.TriggeredSymbols, s)
			}
		}
		if v.TriggerLayer == "" {
			v.TriggerLayer = floorVerdict.TriggerLayer
		}
	}

	if IsHardFloorBlock(v) {
		v.Verdict = "block"
		v.EffectiveMode = "hard_safety_floor"
		v.Grade = "F"
		if v.DeliverabilityScore > 10 {
			v.DeliverabilityScore = 0
		}
		if v.TriggerLayer == "" {
			if v.AIPhishScore >= HardFloorAIPhishScore {
				v.TriggerLayer = "L4_hard_safety_floor"
			} else {
				v.TriggerLayer = "L3_hard_safety_floor"
			}
		}
	}
	return v
}

// SanitizeDangerousHTML strips active script/embed tags, inline event handlers, and javascript: URIs
// before storing untrusted inbound HTML bodies in Spam/Quarantine.
func SanitizeDangerousHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	clean := scriptBlockRe.ReplaceAllString(raw, "")
	clean = scriptTagOpenRe.ReplaceAllString(clean, "")
	clean = inlineEventRe.ReplaceAllString(clean, "data-blocked-event=")
	clean = jsProtoRe.ReplaceAllString(clean, "blocked:")
	return clean
}
