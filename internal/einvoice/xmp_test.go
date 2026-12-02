package einvoice

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddFacturXMetadata(t *testing.T) {
	in, err := os.ReadFile("testdata/typst-a3b.pdf")
	require.NoError(t, err)

	out, err := AddFacturXMetadata(in)
	require.NoError(t, err)
	s := string(out)

	assert.Contains(t, s, "<?xpacket begin=\"\ufeff\"")
	assert.Equal(t, in, out[:len(in)], "original bytes stay unchanged")
	for _, v := range []string{
		"<fx:DocumentType>INVOICE</fx:DocumentType>",
		"<fx:DocumentFileName>factur-x.xml</fx:DocumentFileName>",
		"<fx:Version>1.0</fx:Version>",
		"<fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>",
		`xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"`,
	} {
		assert.Contains(t, s, v)
	}
	schemas := regexp.MustCompile(`(?s)<pdfaExtension:schemas>.*?</pdfaExtension:schemas>`).FindString(s[len(in):])
	assert.Contains(t, schemas, "Factur-X PDFA Extension Schema")

	starts := regexp.MustCompile(`startxref\s+(\d+)`).FindAllStringSubmatch(s, -1)
	last, err := strconv.Atoi(starts[len(starts)-1][1])
	require.NoError(t, err)
	assert.Equal(t, "xref", s[last:last+4])
	oldStart := starts[len(starts)-2][1]
	assert.Contains(t, s[last:], "/Prev "+oldStart)
}

func TestAddFacturXMetadata_NoXMP(t *testing.T) {
	_, err := AddFacturXMetadata([]byte("%PDF-1.7\ntrailer\n<</Size 1>>\nstartxref\n0\n%%EOF\n"))
	assert.Error(t, err)
}
