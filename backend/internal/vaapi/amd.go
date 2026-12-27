package vaapi

// VendorAMD is AMD graphics with Mesa's radeonsi driver, in the image for AMD
// graphics.
const VendorAMD = "amd"

// AMD tone maps the scaled frames on the CPU for both HDR10 and HLG.
// Download P010 frames and upload NV12 frames to the same VAAPI device.
var amd = vendor{
	name: VendorAMD,
	matches: func(driver string) bool {
		return containsFold(driver, "radeonsi") || containsFold(driver, "AMD")
	},
	toneMap: func(size string) ([]string, string) {
		return []string{"-filter_hw_device", "va"},
			"scale_vaapi=" + size + ":format=p010,hwdownload,format=p010le," +
				"zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709," +
				"tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv," +
				"format=yuv420p,format=nv12,hwupload"
	},
}
