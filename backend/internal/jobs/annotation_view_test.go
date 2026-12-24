package jobs

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestMatchCosinePeaksGreedyAndFraction(t *testing.T) {
	observed := []ms2Peak{{MZ: 100, Intensity: 100}, {MZ: 150, Intensity: 25}, {MZ: 200, Intensity: 9}}
	library := []ms2Peak{{MZ: 100.001, Intensity: 100}, {MZ: 150.002, Intensity: 25}, {MZ: 250, Intensity: 100}}
	cosine, fraction, matched, pairs := matchCosinePeaks(observed, library, 20)
	// sqrt weights are 10,5,3 and 10,5,10; one tolerated match each for 100/150.
	expected := (10*10 + 5*5) / (math.Sqrt(134) * math.Sqrt(225))
	if math.Abs(cosine-expected) > 1e-12 {
		t.Fatalf("cosine=%v want %v", cosine, expected)
	}
	if matched != 2 || len(pairs) != 2 {
		t.Fatalf("matched=%d pairs=%+v", matched, pairs)
	}
	wantFraction := 2.0 / 3.0
	if math.Abs(fraction-wantFraction) > 1e-12 {
		t.Fatalf("fraction=%v want %v", fraction, wantFraction)
	}
	if pairs[0].ObservedMZ != 100 || pairs[0].LibraryMZ != 100.001 || pairs[0].PPM <= 0 {
		t.Fatalf("unexpected matched pair: %+v", pairs[0])
	}
	if c, f, m, _ := matchCosinePeaks(observed[:2], library, 20); c != 0 || f != 0 || m != 0 {
		t.Fatalf("fewer than 3 peaks must yield zero cosine: %v %v %v", c, f, m)
	}
}

func TestLibrarySpectrumRecordParsesPeaksAndFields(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "library-spectra.tsv")
	header := "spectrum_id\tsource\tcompound_name\tformula\texact_mass\tinchikey\tadduct\tpolarity\tprecursor_mz\tprecursor_mz_type\tcollision_energy\tinstrument\tspectrum_type\tpeaks\tlicense\tflags\n"
	row := "spec-1\ttidymass\tCitrate\tC6H8O7\t192.027\tKEY\t[M-H]-\tnegative\t191.019\tobserved\t35.0\tOrbitrap\texperimental\t100.0:10 150.5:25 200.0:5\tsome-licence\tflag1\n"
	if err := os.WriteFile(path, []byte(header+row), 0o644); err != nil {
		t.Fatal(err)
	}
	info, peaks, err := librarySpectrumRecord(path, "spec-1")
	if err != nil {
		t.Fatal(err)
	}
	if info["compound_name"] != "Citrate" || info["adduct"] != "[M-H]-" || info["num_peaks"] != 3 {
		t.Fatalf("unexpected library record: %+v", info)
	}
	if len(peaks) != 3 || peaks[0].MZ != 100 || peaks[1].Intensity != 25 {
		t.Fatalf("unexpected library peaks: %+v", peaks)
	}
	if _, _, err := librarySpectrumRecord(path, "missing"); err == nil {
		t.Fatal("expected not-found error for missing spectrum")
	}
}

func TestParsePeakPairsAndResolveMzML(t *testing.T) {
	peaks := parsePeakPairs("200:5 bad 100:10 150.5:25 -1:2 120:0")
	if len(peaks) != 3 || peaks[0].MZ != 100 || peaks[2].MZ != 200 {
		t.Fatalf("unexpected parsed peaks: %+v", peaks)
	}
	root := t.TempDir()
	nested := filepath.Join(root, "mzml", "neg", "QC_01.mzML")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := resolveMzMLPath(root, "/work/mzml/neg/QC_01.mzML")
	if got != nested {
		t.Fatalf("resolved %q want %q", got, nested)
	}
	if got := resolveMzMLPath(root, "/work/does/not/exist.mzML"); got != "" {
		t.Fatalf("expected empty for missing mzML, got %q", got)
	}
}
