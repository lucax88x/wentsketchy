//go:build darwin && cgo

package textwidth

/*
#cgo LDFLAGS: -framework CoreFoundation -framework CoreText
#include <CoreFoundation/CoreFoundation.h>
#include <CoreText/CoreText.h>
#include <stdlib.h>

static int measure_text(const char *text, const char *family, const char *style, double size) {
    CFStringRef string = CFStringCreateWithCString(NULL, text, kCFStringEncodingUTF8);
    CFStringRef font_family = CFStringCreateWithCString(NULL, family, kCFStringEncodingUTF8);
    CFStringRef font_style = CFStringCreateWithCString(NULL, style, kCFStringEncodingUTF8);
    if (!string || !font_family || !font_style) {
        if (string) CFRelease(string);
        if (font_family) CFRelease(font_family);
        if (font_style) CFRelease(font_style);
        return -1;
    }
    const void *keys[] = {kCTFontFamilyNameAttribute, kCTFontStyleNameAttribute};
    const void *values[] = {font_family, font_style};
    CFDictionaryRef attributes = CFDictionaryCreate(NULL, keys, values, 2,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CTFontDescriptorRef descriptor = CTFontDescriptorCreateWithAttributes(attributes);
    CTFontRef font = CTFontCreateWithFontDescriptor(descriptor, size, NULL);
    const void *text_keys[] = {kCTFontAttributeName};
    const void *text_values[] = {font};
    CFDictionaryRef text_attributes = CFDictionaryCreate(NULL, text_keys, text_values, 1,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFAttributedStringRef attributed = CFAttributedStringCreate(NULL, string, text_attributes);
    CTLineRef line = CTLineCreateWithAttributedString(attributed);
    CGRect bounds = CTLineGetBoundsWithOptions(line, kCTLineBoundsUseGlyphPathBounds);
    int width = (int)(bounds.size.width + 1.5);
    CFRelease(line);
    CFRelease(attributed);
    CFRelease(text_attributes);
    CFRelease(font);
    CFRelease(descriptor);
    CFRelease(attributes);
    CFRelease(font_style);
    CFRelease(font_family);
    CFRelease(string);
    return width;
}
*/
import "C"

import "unsafe"

// Measure uses the same CoreText glyph bounds as SketchyBar without inspecting windows.
func Measure(text, family, style string, size float64) int {
	cText, cFamily, cStyle := C.CString(text), C.CString(family), C.CString(style)
	defer C.free(unsafe.Pointer(cText))
	defer C.free(unsafe.Pointer(cFamily))
	defer C.free(unsafe.Pointer(cStyle))
	width := int(C.measure_text(cText, cFamily, cStyle, C.double(size)))
	if width < 0 {
		return estimate(text, size)
	}
	return width
}
