package scanner

import "strings"

// Kind is a broad file type, based on the file extension.
type Kind string

const (
	KindVideo     Kind = "video"
	KindImage     Kind = "image"
	KindAudio     Kind = "audio"
	KindDocument  Kind = "document"
	KindArchive   Kind = "archive"
	KindDiskImage Kind = "disk-image"
	KindProgram   Kind = "program"
	KindDatabase  Kind = "database"
	KindOther     Kind = "other"
)

var kindsByExtension = func() map[string]Kind {
	m := map[string]Kind{}
	for kind, list := range map[Kind]string{
		KindVideo:     "mp4 mkv avi mov wmv webm m4v flv mpg mpeg ts m2ts 3gp",
		KindImage:     "jpg jpeg png gif bmp tif tiff webp heic raw cr2 nef arw dng psd ai svg ico",
		KindAudio:     "mp3 wav flac aac ogg m4a wma aiff opus",
		KindDocument:  "pdf doc docx xls xlsx ppt pptx odt ods odp txt rtf csv md epub",
		KindArchive:   "zip rar 7z tar gz tgz bz2 xz zst cab wpress bak jar",
		KindDiskImage: "iso img vhd vhdx vmdk vdi qcow2 wim esd",
		KindProgram:   "exe msi msix appx dll sys apk",
		KindDatabase:  "sql db sqlite sqlite3 mdf ldf ibd mdb accdb pst ost",
	} {
		for ext := range strings.FieldsSeq(list) {
			m[ext] = kind
		}
	}
	return m
}()

// KindOf returns the kind of a file from its name.
func KindOf(name string) Kind {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 || len(name)-dot > 9 {
		return KindOther
	}
	if kind, ok := kindsByExtension[strings.ToLower(name[dot+1:])]; ok {
		return kind
	}
	return KindOther
}
