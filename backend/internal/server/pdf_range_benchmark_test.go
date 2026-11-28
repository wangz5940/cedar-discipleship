package server

import "testing"

func BenchmarkPDFRangeGeneratedCacheStore(b *testing.B) {
	for _, mode := range []string{"snapshot", "owned"} {
		b.Run("mode="+mode, func(b *testing.B) {
			cache := newPDFRangeCache(1, 2<<20)
			key := pdfRangeCacheKey{groupID: 1, assetID: 10, pages: "1-2", sourceSize: 2 << 20}
			b.ReportAllocs()
			for b.Loop() {
				payload := make([]byte, 1<<20)
				copy(payload, "%PDF-generated")
				var stored bool
				if mode == "owned" {
					stored = cache.putOwned(key, payload)
				} else {
					stored = cache.Put(key, payload)
				}
				if !stored {
					b.Fatal("generated PDF was rejected")
				}
			}
		})
	}
}
