package einvoice

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
)

var (
	metadataRef = regexp.MustCompile(`/Metadata (\d+) 0 R`)
	startxref   = regexp.MustCompile(`startxref\s+(\d+)\s+%%EOF\s*$`)
	trailerRe   = regexp.MustCompile(`(?s)trailer\s*<<(.*?)>>\s*startxref`)
	sizeRe      = regexp.MustCompile(`/Size (\d+)`)
	rootRe      = regexp.MustCompile(`/Root \d+ 0 R`)
	infoRe      = regexp.MustCompile(`/Info \d+ 0 R`)
	idRe        = regexp.MustCompile(`/ID\s*\[.*?\]`)
)

// AddFacturXMetadata appends an incremental update that adds the Factur-X
// extension schema and fx: properties to the uncompressed XMP of a PDF/A-3 file.
func AddFacturXMetadata(pdf []byte) ([]byte, error) {
	const bag = "<pdfaExtension:schemas><rdf:Bag>"
	start := bytes.Index(pdf, []byte("<x:xmpmeta"))
	end := bytes.Index(pdf, []byte("</x:xmpmeta>"))
	if start < 0 || end < 0 {
		return nil, errors.New("no uncompressed XMP found")
	}
	xmp := string(pdf[start : end+len("</x:xmpmeta>")])
	if !bytes.Contains([]byte(xmp), []byte(bag)) {
		return nil, errors.New("no pdfaExtension schema bag")
	}
	xmp = string(bytes.Replace([]byte(xmp), []byte(bag), []byte(bag+fxSchema), 1))
	xmp = string(bytes.Replace([]byte(xmp), []byte("</rdf:RDF>"), []byte(fxDesc+"</rdf:RDF>"), 1))
	xmp = `<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>` + xmp + `<?xpacket end="w"?>`

	ref := metadataRef.FindSubmatch(pdf)
	prev := startxref.FindSubmatch(pdf)
	trailers := trailerRe.FindAllSubmatch(pdf, -1)
	if ref == nil || prev == nil || trailers == nil {
		return nil, errors.New("no /Metadata reference or classic trailer")
	}
	tr := string(trailers[len(trailers)-1][1])
	size := sizeRe.FindStringSubmatch(tr)
	root := rootRe.FindString(tr)
	if size == nil || root == "" {
		return nil, errors.New("trailer without /Size or /Root")
	}

	var out bytes.Buffer
	out.Write(pdf)
	if pdf[len(pdf)-1] != '\n' {
		out.WriteByte('\n')
	}
	off := out.Len()
	fmt.Fprintf(&out, "%s 0 obj\n<</Type/Metadata/Subtype/XML/Length %d>>\nstream\n%s\nendstream\nendobj\n", ref[1], len(xmp), xmp)
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n%s 1\n%010d 00000 n\r\ntrailer\n<</Size %s %s %s %s /Prev %s>>\nstartxref\n%d\n%%%%EOF\n",
		ref[1], off, size[1], root, infoRe.FindString(tr), idRe.FindString(tr), prev[1], xref)
	return out.Bytes(), nil
}

const fxSchema = `<rdf:li rdf:parseType="Resource"><pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema><pdfaSchema:namespaceURI>urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#</pdfaSchema:namespaceURI><pdfaSchema:prefix>fx</pdfaSchema:prefix><pdfaSchema:property><rdf:Seq>` +
	`<rdf:li rdf:parseType="Resource"><pdfaProperty:name>DocumentFileName</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>name of the embedded XML invoice file</pdfaProperty:description></rdf:li>` +
	`<rdf:li rdf:parseType="Resource"><pdfaProperty:name>DocumentType</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>INVOICE</pdfaProperty:description></rdf:li>` +
	`<rdf:li rdf:parseType="Resource"><pdfaProperty:name>Version</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>The actual version of the Factur-X XML schema</pdfaProperty:description></rdf:li>` +
	`<rdf:li rdf:parseType="Resource"><pdfaProperty:name>ConformanceLevel</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>The conformance level of the embedded Factur-X data</pdfaProperty:description></rdf:li>` +
	`</rdf:Seq></pdfaSchema:property></rdf:li>`

const fxDesc = `<rdf:Description rdf:about="" xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"><fx:DocumentType>INVOICE</fx:DocumentType><fx:DocumentFileName>factur-x.xml</fx:DocumentFileName><fx:Version>1.0</fx:Version><fx:ConformanceLevel>EN 16931</fx:ConformanceLevel></rdf:Description>`
