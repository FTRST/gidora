# W5 Thumbnails, and pictures inside texts

[Issue 157](https://github.com/occupysaas/gidora/issues/157) · [Plan](../superpowers/plans/2026-12-26-pictures.md)

## Why

A screenshot says most where the text talks about it. A list of files is easier to
scan with small pictures than with names alone.

## Decisions

### Previews

- **Made on the server with Go's own decoders** for PNG, JPEG and GIF, and a small
  scaler that averages. The content decides what a file is, not its name or type.
  WebP, SVG and everything else gets no preview, because Go has no decoder for WebP
  and an SVG can hold scripts. A dependency would bring more code that reads hostile
  files.
  In the list of files a WebP picture of up to 5 MB still shows itself, as before.
- **Limits.** The size in the header and the kind of picture say how much memory
  decoding takes. More than 200 million bytes, which is about 50 megapixels of a usual
  photo, is refused before decoding. Two previews are made at once, each in at most
  20 seconds. Only the first frame of a GIF is read.
- **The preview is a new JPEG, or a PNG if something is transparent.** Nothing else of
  the original is in it, such as where a photo was taken. The rotation that cameras
  note in a JPEG is applied first.
- **Stored** when someone first looks, in two sizes that fit into 256 and 1024 pixels.
  Making them for every request would let one file keep the server busy again and
  again. That no preview could be made is stored too. They are rows of the database,
  so they go away with their file.
- **`getAttachmentThumbnail`** checks access like the file itself, on each request, and
  answers with the same careful headers. `width` and `height` are the most that
  a preview may have, and 256 when both are missing. Pictures are never enlarged. Without
  a preview it says 404. There is no made-up default picture, so `fallbackToDefault`
  changes nothing.

### Pictures in texts

- **The published format:** `mediaSingle` with one `media` of the type `file`, and
  `alt`. The published `id` belongs to Atlassian's own file service, which Gidora
  doesn't have. Here it is the ID of the attachment, as text, and `collection` is empty.
- **Only files of the same issue.** The server checks each picture that a text
  didn't have before: a PNG, JPEG or GIF on this issue. Everything else gets one
  400, so nobody learns whether a file exists elsewhere. That includes `external`
  addresses, which would tell a stranger who reads the issue. The web app never loads
  one, not even from an old or imported text. `media` in `mediaGroup` and `mediaInline`
  follow the same rule.
- **What a text already had stays allowed.** So it can be saved again after its picture
  was deleted. The page then shows the description of the picture and says that it
  is gone. The confirmation for deleting any picture says that this will happen. It
  doesn't say where, because that could give away a limited comment.
- **A new issue has no files yet,** so its form offers no pictures. Files can be chosen
  below it, and used in the text afterwards. Creating the issue first and changing its
  text in a second step could fail halfway.
- **Permission.** Adding a picture is adding a file. Someone who can't add files keeps
  the pictures that are there.

### The editor

- Paste, drop or choose. The file is uploaded at once, and the picture appears where the
  cursor was, without moving it. Until then the text can't be saved, but can be written.
- A field for the description opens with the picture and doesn't take the focus. It also
  opens for a picture that is selected, with the arrow keys or a click.
- The file belongs to the issue, also if the text is given up or only for some readers.
  The editor says so as soon as a picture was added. Deleting it silently could break
  another text.
- Text that comes with a picture of itself, as from a spreadsheet, is pasted as text.
- A picture copied from another issue isn't pasted, because the server would refuse the
  whole text.

### Elsewhere

- Version 2 of the API only takes texts and never returns one, and emails quote none.
  So nothing had to be converted.
- Search doesn't look at descriptions of pictures, as it doesn't look at mentions.
- **Import from Jira.** The public API doesn't say how the `id` of a picture in a text
  belongs to an attachment. Gidora doesn't guess. The picture shows its description
  and says that it can't be shown, and the report counts them. The files themselves come
  over. An `id` that looks like one of ours gets the prefix `jira-`.

## What changes

A table for previews, one operation, the `thumbnail` of an attachment, a check wherever
a text is saved, a node in the editor and a finding in the import report.

## Tests

Check hostile and broken files, rotation and metadata, access and issue security,
references to other issues, deleted pictures and imports. In the browser: paste, choose,
keys, failure, deleted pictures, people who can't add files, narrow screens.

## Left for later

Sizes, captions and alignment of pictures. They are kept but not shown. Previews of
WebP. Choosing a file that is already on the issue. Files for only some readers.
