package com.teanode.app.chats

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FileViewingTest {
    @Test fun `a pdf is known by its type or by its name when the type is missing`() {
        assertEquals(FileViewKind.Pdf, FileViewing.kindOf("application/pdf", "notes"))
        assertEquals(FileViewKind.Pdf, FileViewing.kindOf("application/pdf; charset=binary", ""))
        assertEquals(FileViewKind.Pdf, FileViewing.kindOf("", "Sample Report.PDF"))
        assertEquals(FileViewKind.Pdf, FileViewing.kindOf("application/octet-stream", "sample.pdf"))
    }

    @Test fun `text files of many types are shown as words`() {
        assertEquals(FileViewKind.Text, FileViewing.kindOf("text/plain", "a"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("text/html", "page.html"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("application/json", "data"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("application/vnd.example+json", "data"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("", "sample.yaml"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("application/octet-stream", "table.csv"))
        assertEquals(FileViewKind.Text, FileViewing.kindOf("", "server.log"))
    }

    @Test fun `pictures and media keep their own viewers`() {
        assertEquals(FileViewKind.Picture, FileViewing.kindOf("image/png", "a"))
        assertEquals(FileViewKind.Picture, FileViewing.kindOf("", "photo.jpeg"))
        assertEquals(FileViewKind.Media, FileViewing.kindOf("video/mp4", "a"))
        assertEquals(FileViewKind.Media, FileViewing.kindOf("audio/mpeg", "a"))
        assertEquals(FileViewKind.Media, FileViewing.kindOf("", "clip.m4a"))
    }

    @Test fun `office documents and unknown files are left to the browser`() {
        assertEquals(FileViewKind.Other, FileViewing.kindOf("application/vnd.openxmlformats-officedocument.wordprocessingml.document", "sample.docx"))
        assertEquals(FileViewKind.Other, FileViewing.kindOf("", "sample.docx"))
        assertEquals(FileViewKind.Other, FileViewing.kindOf("", ""))
        assertEquals(FileViewKind.Other, FileViewing.kindOf("application/zip", "notes.txt"))
    }

    @Test fun `a file with no name or type is a pdf when its bytes begin like one`() {
        assertTrue(FileViewing.isPdfBytes("%PDF-1.7 sample".toByteArray()))
        assertFalse(FileViewing.isPdfBytes("hello".toByteArray()))
        assertFalse(FileViewing.isPdfBytes(ByteArray(0)))
    }
}
