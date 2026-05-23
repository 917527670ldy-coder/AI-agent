package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"logic-grpc-service/internal/model"

	pdf2 "github.com/ledongthuc/pdf"
	pdf "rsc.io/pdf"
)

// extractResumeTextForRAG 从 OSS 读取简历并提取文本。
// 提取失败时返回空串，不影响主流程。
func (s *AIChatService) extractResumeTextForRAG(ctx context.Context, resume model.Resume) string {
	_ = ctx
	if s.oss == nil || strings.TrimSpace(resume.ObjectKey) == "" {
		return ""
	}

	data, err := s.oss.GetBytes(resume.ObjectKey)
	if err != nil || len(data) == 0 {
		log.Printf("rag resume read oss failed: resume_id=%d object_key=%s err=%v", resume.ID, resume.ObjectKey, err)
		return ""
	}
	log.Printf(
		"rag resume read oss ok: resume_id=%d object_key=%s file_type=%s size=%d",
		resume.ID,
		resume.ObjectKey,
		resume.FileType,
		len(data),
	)

	fileType := strings.ToLower(strings.TrimSpace(resume.FileType))
	switch fileType {
	case "pdf":
		return extractPDFText(data)
	case "docx":
		return extractDOCXText(data)
	case "doc":
		return ""
	default:
		lowerName := strings.ToLower(strings.TrimSpace(resume.FileName))
		if strings.HasSuffix(lowerName, ".pdf") {
			return extractPDFText(data)
		}
		if strings.HasSuffix(lowerName, ".docx") {
			return extractDOCXText(data)
		}
		return ""
	}
}

// extractPDFText：提取顺序
// 1) pdftotext 命令（最稳定）
// 2) rsc.io/pdf
// 3) ledongthuc/pdf
// 4) OCR（pdftoppm + tesseract）
func extractPDFText(data []byte) (result string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("extract pdf text panic recovered: %v", r)
			result = extractPDFTextByCommand(data)
		}
	}()

	// 优先命令提取，兼容性更强
	if text := extractPDFTextByCommand(data); text != "" {
		return text
	}

	// 再尝试 rsc.io/pdf
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err == nil {
		var out strings.Builder
		numPage := reader.NumPage()
		for i := 1; i <= numPage; i++ {
			page := reader.Page(i)
			if page.V.IsNull() {
				continue
			}
			content := page.Content()
			for _, t := range content.Text {
				out.WriteString(t.S)
				out.WriteByte(' ')
			}
			out.WriteByte('\n')
		}
		if text := normalizeExtractedText(out.String()); text != "" {
			return text
		}
	} else {
		log.Printf("extract pdf text by rsc failed: %v", err)
	}

	// 再尝试 ledongthuc/pdf
	if text := extractPDFTextFallback(data); text != "" {
		return text
	}

	// 最后 OCR
	return extractPDFTextByOCR(data)
}

func extractPDFTextFallback(data []byte) string {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("extract pdf fallback panic recovered: %v", r)
		}
	}()

	reader, err := pdf2.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		log.Printf("extract pdf fallback new reader failed: %v", err)
		return ""
	}
	textReader, err := reader.GetPlainText()
	if err != nil {
		log.Printf("extract pdf fallback plain text failed: %v", err)
		return ""
	}

	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(textReader)
	return normalizeExtractedText(buf.String())
}

// extractPDFTextByCommand 用 pdftotext 从 PDF 中提取文本。
func extractPDFTextByCommand(data []byte) string {
	bin, err := findPDFToTextBinary()
	if err != nil {
		log.Printf("extract pdf command fallback cannot find pdftotext: %v", err)
		return ""
	}

	tmpDir, err := os.MkdirTemp("", "rag-pdf-*")
	if err != nil {
		log.Printf("extract pdf command fallback create temp dir failed: %v", err)
		return ""
	}
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "resume.pdf")
	txtPath := filepath.Join(tmpDir, "resume.txt")
	if err := os.WriteFile(pdfPath, data, 0600); err != nil {
		log.Printf("extract pdf command fallback write temp pdf failed: %v", err)
		return ""
	}

	cmd := exec.Command(bin, "-enc", "UTF-8", "-layout", pdfPath, txtPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("extract pdf command fallback exec failed: %v output=%s", err, string(out))
		return ""
	}

	textBytes, err := os.ReadFile(txtPath)
	if err != nil {
		log.Printf("extract pdf command fallback read text failed: %v", err)
		return ""
	}
	text := normalizeExtractedText(string(textBytes))
	if text == "" {
		log.Printf("extract pdf command fallback got empty text")
		return ""
	}

	log.Printf("extract pdf command fallback success: bin=%s text_len=%d", bin, len(text))
	return text
}

// extractPDFTextByOCR 使用 pdftoppm + tesseract 做图片 PDF 的 OCR 兜底。
func extractPDFTextByOCR(data []byte) string {
	pdftoppmBin, err1 := findBinary("pdftoppm", []string{
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", "pdftoppm.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "poppler", "Library", "bin", "pdftoppm.exe"),
	})
	tesseractBin, err2 := findBinary("tesseract", []string{
		filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR", "tesseract.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Tesseract-OCR", "tesseract.exe"),
	})
	if err1 != nil || err2 != nil {
		log.Printf("extract pdf ocr unavailable: pdftoppm=%v tesseract=%v", err1, err2)
		return ""
	}

	tmpDir, err := os.MkdirTemp("", "rag-pdf-ocr-*")
	if err != nil {
		log.Printf("extract pdf ocr create temp dir failed: %v", err)
		return ""
	}
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "resume.pdf")
	if err := os.WriteFile(pdfPath, data, 0600); err != nil {
		log.Printf("extract pdf ocr write pdf failed: %v", err)
		return ""
	}

	// 先转图片
	imgPrefix := filepath.Join(tmpDir, "page")
	ppmCmd := exec.Command(pdftoppmBin, "-f", "1", "-l", "5", "-r", "200", "-png", pdfPath, imgPrefix)
	if out, err := ppmCmd.CombinedOutput(); err != nil {
		log.Printf("extract pdf ocr pdftoppm failed: %v output=%s", err, string(out))
		return ""
	}

	images, _ := filepath.Glob(filepath.Join(tmpDir, "page-*.png"))
	if len(images) == 0 {
		log.Printf("extract pdf ocr no images generated")
		return ""
	}

	// 再 OCR
	var out strings.Builder
	for _, img := range images {
		txtBase := strings.TrimSuffix(img, filepath.Ext(img))
		ocrCmd := exec.Command(tesseractBin, img, txtBase, "-l", "chi_sim+eng")
		if o, err := ocrCmd.CombinedOutput(); err != nil {
			log.Printf("extract pdf ocr tesseract failed: img=%s err=%v output=%s", img, err, string(o))
			continue
		}
		txtPath := txtBase + ".txt"
		b, err := os.ReadFile(txtPath)
		if err != nil {
			continue
		}
		out.Write(b)
		out.WriteByte('\n')
	}

	text := normalizeExtractedText(out.String())
	if text == "" {
		log.Printf("extract pdf ocr empty text")
		return ""
	}
	log.Printf("extract pdf ocr success: text_len=%d", len(text))
	return text
}

func findPDFToTextBinary() (string, error) {
	return findBinary("pdftotext", []string{
		// winget links
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", "pdftotext.exe"),
		// common install dirs
		filepath.Join(os.Getenv("ProgramFiles"), "poppler", "Library", "bin", "pdftotext.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "poppler-25.07.0", "Library", "bin", "pdftotext.exe"),
		filepath.Join(os.Getenv("ChocolateyInstall"), "bin", "pdftotext.exe"),
	})
}

// findBinary 会先查 PATH，再查候选路径，再查 winget 的 Packages 目录。
func findBinary(name string, candidates []string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath(name + ".exe"); err == nil {
		return p, nil
	}

	for _, c := range candidates {
		if strings.TrimSpace(c) == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(base) != "" {
		pattern := filepath.Join(base, "Microsoft", "WinGet", "Packages", "*", "*", "Library", "bin", name+".exe")
		if matches, err := filepath.Glob(pattern); err == nil && len(matches) > 0 {
			last := matches[len(matches)-1]
			if _, err := os.Stat(last); err == nil {
				return last, nil
			}
		}
	}

	return "", errors.New(name + " not found in PATH or common install dirs")
}

func extractDOCXText(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}

	var documentXML []byte
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return ""
		}
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		documentXML = buf.Bytes()
		break
	}
	if len(documentXML) == 0 {
		return ""
	}

	type textNode struct {
		Text string `xml:",chardata"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(documentXML))
	var out strings.Builder
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch elem := tok.(type) {
		case xml.StartElement:
			if elem.Name.Local == "t" {
				var node textNode
				if decodeErr := decoder.DecodeElement(&node, &elem); decodeErr == nil {
					out.WriteString(node.Text)
					out.WriteByte(' ')
				}
			}
		}
	}

	return normalizeExtractedText(out.String())
}

func normalizeExtractedText(text string) string {
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

