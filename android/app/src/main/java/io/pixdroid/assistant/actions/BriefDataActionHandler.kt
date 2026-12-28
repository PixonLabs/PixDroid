package io.pixdroid.assistant.actions

import android.content.Context
import io.pixdroid.brief.loadInvestments
import io.pixdroid.brief.loadNews
import io.pixdroid.brief.movesLine
import io.pixdroid.core.data.remote.dto.ToolRequest
import io.pixdroid.core.data.remote.dto.ToolResponse

/**
 * News and prices for the daily message: the phone holds the choices and fetches, the backend only asks.
 * The backend takes an answer that starts with "- " as data, an empty one as nothing, anything else as a failure.
 */
class BriefDataActionHandler : ActionHandler {
    override val supportedActions = setOf("brief_data")

    override suspend fun handle(request: ToolRequest, context: Context): ToolResponse {
        val id = request.requestId
        return when (request.stringParam("card")) {
            "news" -> {
                val (items, note) = loadNews(context, max = 12)
                if (note != null) ToolResponse(id, false, error = note)
                else ToolResponse(id, true, result = items.joinToString("\n") { "- ${it.title} (${it.source})" })
            }
            "investments" -> {
                // Longer than the page waits, shorter than the backend does.
                val (holdings, note) = loadInvestments(context, waitMs = 30_000)
                val line = movesLine(holdings)
                if (line.isEmpty() && holdings.isNotEmpty()) ToolResponse(id, false, error = note ?: "Google Finance has no prices.")
                else ToolResponse(id, true, result = line)
            }
            else -> ToolResponse(id, false, error = "card must be news or investments")
        }
    }
}
