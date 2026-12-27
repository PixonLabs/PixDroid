package io.pixdroid.prefs

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class MemoryScreenTest {
    @Test
    fun `learn switch reads and writes tools memory learn`() {
        assertTrue(readLearn(learnPatch(true)))
        assertFalse(readLearn(learnPatch(false)))
        assertFalse(readLearn(Json.parseToJsonElement("{}").jsonObject))
    }

    @Test
    fun `save keeps lessons added while the screen was open`() {
        assertEquals("- a\n- new\n", mergeLessons("- a\n- b\n", "- a\n- b\n- new\n", "- a\n"))
        assertEquals("- edited", mergeLessons("- a\n", "- a\n", "- edited"))
        assertEquals("- new\n", mergeLessons("", "- new\n", ""))
    }
}
