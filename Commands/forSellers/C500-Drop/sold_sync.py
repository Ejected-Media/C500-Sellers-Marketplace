import os
import discord
from aiohttp import web
from discord.ext import commands

INTERNAL_BOT_TOKEN = os.getenv("INTERNAL_BOT_TOKEN", "")
SOLD_SYNC_PORT = int(os.getenv("SOLD_SYNC_PORT", "8081"))


def build_sold_embed(original_embed: discord.Embed, item_id: str) -> discord.Embed:
    """Update embed color and status field to reflect that the item is sold."""
    embed = original_embed.copy()
    embed.color = discord.Color.from_str("#1E293B")

    updated_status = False
    for idx, field in enumerate(embed.fields):
        if field.name.lower() in {"status", "availability"}:
            embed.set_field_at(idx, name=field.name, value="Sold Out", inline=field.inline)
            updated_status = True
            break

    if not updated_status:
        embed.add_field(name="Status", value="Sold Out", inline=True)

    footer_text = embed.footer.text or ""
    sold_tag = f"Sold • ID: {item_id}"
    if sold_tag not in footer_text:
        embed.set_footer(
            text=f"{footer_text} | {sold_tag}".strip(" |") if footer_text else sold_tag
        )

    return embed


def build_sold_view(item_id: str) -> discord.ui.View:
    """Return a disabled view so the Buy button can no longer be clicked."""
    view = discord.ui.View(timeout=None)
    sold_button = discord.ui.Button(
        label="Sold Out",
        style=discord.ButtonStyle.secondary,
        custom_id=f"buy_btn:{item_id}",
        disabled=True,
    )
    view.add_item(sold_button)
    return view


async def mark_drop_message_sold(
    bot: commands.Bot,
    channel_id: int,
    message_id: int,
    item_id: str,
) -> tuple[bool, str]:
    """Fetch the drop message and update its embed and Buy button to Sold Out."""
    channel = bot.get_channel(channel_id)
    if channel is None:
        try:
            channel = await bot.fetch_channel(channel_id)
        except discord.HTTPException as exc:
            return False, f"Failed to fetch channel {channel_id}: {exc}"

    if not isinstance(channel, (discord.TextChannel, discord.Thread)):
        return False, f"Channel {channel_id} does not support message editing"

    try:
        message = await channel.fetch_message(message_id)
    except discord.NotFound:
        return False, f"Message {message_id} not found in channel {channel_id}"
    except discord.HTTPException as exc:
        return False, f"Failed to fetch message {message_id}: {exc}"

    base_embed = message.embeds[0] if message.embeds else discord.Embed(
        title="Item Sold",
        color=discord.Color.from_str("#1E293B"),
    )
    sold_embed = build_sold_embed(base_embed, item_id=item_id)
    sold_view = build_sold_view(item_id=item_id)

    try:
        await message.edit(embed=sold_embed, view=sold_view)
    except discord.HTTPException as exc:
        return False, f"Failed to edit message {message_id}: {exc}"

    return True, "Updated drop embed and disabled Buy button"


def create_sold_webhook_app(bot: commands.Bot) -> web.Application:
    """aiohttp server called by Go when an item transitions to 'sold'."""
    app = web.Application()

    async def handle_item_sold(request: web.Request) -> web.Response:
        if INTERNAL_BOT_TOKEN:
            auth = request.headers.get("Authorization", "")
            if auth != f"Bearer {INTERNAL_BOT_TOKEN}":
                return web.json_response(
                    {"success": False, "error": "Unauthorized"},
                    status=401,
                )

        try:
            payload = await request.json()
        except Exception:
            return web.json_response(
                {"success": False, "error": "Invalid JSON payload"},
                status=400,
            )

        item_id = str(payload.get("item_id", "")).strip()
        raw_channel_id = payload.get("channel_id")
        raw_message_id = payload.get("message_id")

        if not item_id or not raw_channel_id or not raw_message_id:
            return web.json_response(
                {
                    "success": False,
                    "error": "item_id, channel_id, and message_id are required",
                },
                status=400,
            )

        try:
            channel_id = int(raw_channel_id)
            message_id = int(raw_message_id)
        except (TypeError, ValueError):
            return web.json_response(
                {"success": False, "error": "channel_id and message_id must be integers"},
                status=400,
            )

        ok, detail = await mark_drop_message_sold(
            bot=bot,
            channel_id=channel_id,
            message_id=message_id,
            item_id=item_id,
        )
        if not ok:
            return web.json_response(
                {"success": False, "error": detail},
                status=502,
            )

        return web.json_response(
            {"success": True, "item_id": item_id, "status": "sold"},
            status=200,
        )

    app.router.add_post("/api/internal/notify-item-sold", handle_item_sold)
    return app
