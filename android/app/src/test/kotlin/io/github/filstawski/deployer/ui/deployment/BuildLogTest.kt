package io.github.filstawski.deployer.ui.deployment

import org.junit.Assert.assertEquals
import org.junit.Test

class BuildLogTest {
    @Test fun countsTheLinesThatCameAfter() {
        assertEquals("the log grew", 1, added(listOf("a", "b"), listOf("a", "b", "c")))
        assertEquals("the oldest left at the top", 2, added(listOf("a", "b", "c"), listOf("c", "d", "e")))
        assertEquals("nothing new", 0, added(listOf("a", "b"), listOf("a", "b")))
        assertEquals("more was written than fits", 3, added(listOf("a", "b", "c"), listOf("x", "y", "z")))
        assertEquals("the first lines", 2, added(emptyList(), listOf("a", "b")))
    }
}
