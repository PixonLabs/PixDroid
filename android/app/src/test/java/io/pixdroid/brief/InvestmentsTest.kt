package io.pixdroid.brief

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class InvestmentsTest {
    @Test
    fun symbolsBecomeExchangeTickerAndNothingElsePasses() {
        mapOf(
            " teva:tlv " to "TLV:TEVA", "TLV:TEVA" to "TLV:TEVA", "aapl" to "AAPL", "btc-usd" to "CURRENCY:BTCUSD",
            "https://www.google.com/finance/quote/AAPL:NASDAQ?hl=en" to "NASDAQ:AAPL",
            "https://www.google.com/finance/beta/quote/USD-ILS" to "CURRENCY:USDILS",
        ).forEach { (typed, want) -> assertEquals(want, normalizeSymbol(typed), typed) }
        listOf("A\",\"x\")", "=IMPORTDATA(1)", "A B", "", "https://evil.example/quote/AAPL", "A:B:C").forEach { assertNull(normalizeSymbol(it), it) }
    }

    @Test
    fun readsTheExportedSheet() {
        val h = parseHoldings(
            "symbol,name,price,changepct,currency\n" +
                "TLV:TEVA,\"Teva, Ltd\",13300,-0.97,ILA\n" +
                "CURRENCY:BTCUSD,,48378.7,,\n" +
                "NOPE:ZZZZ,#N/A,#N/A,#N/A,#N/A\n",
        )
        assertEquals(Holding("TLV:TEVA", "Teva, Ltd", 133.0, -0.97, "ILS"), h[0])
        assertEquals(Holding("CURRENCY:BTCUSD", "BTC/USD", 48378.7, null, "USD"), h[1])
        assertEquals(Holding("NOPE:ZZZZ"), h[2])
        assertEquals("Teva, Ltd  ₪133.00 ▼0.97%", holdingLine(h[0]))
        assertEquals("- Biggest moves: Teva, Ltd ₪133.00 ▼0.97%, BTC/USD \$48,378.70", movesLine(h))
        assertEquals("", movesLine(listOf(h[2])))
    }

    @Test
    fun anOlderCardChoiceGetsTheNewCards() {
        assertEquals(setOf("weather", "news", "investments"), briefCardsFrom("weather", hasFeeds = false))
        assertEquals(setOf("weather"), briefCardsFrom("weather", hasFeeds = true))
    }
}
