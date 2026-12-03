import os
import re
import aiohttp
import discord
from discord.ext import commands

GO_API_BASE_URL = os.getenv("GO_API_BASE_URL", "http://localhost:8080")
CREATE_CHECKOUT_ENDPOINT = f"{GO_API_BASE_URL}/api/internal/create-checkout"


class BuyButton(
    discord.ui.DynamicItem[discord.ui.Button],
    template=r"buy_btn:(?P<item_id>[a-zA-Z0-9_-]+)",
):
    """Persistent dynamic button matching custom_id='buy_btn:<item_id>'."""

    def __init__(self, item_id: str, label: str = "Buy Now"):
        self.item_id = item_id
        super().__init__(
            discord.ui.Button(
                label=label,
                style=discord.ButtonStyle.success,
                custom_id=f"buy_btn:{item_id}",
            )
        )

    @classmethod
    async def from_custom_id(
        cls,
        interaction: discord.Interaction,
        item: discord.ui.Button,
        match: re.Match[str],
    ) -> "BuyButton":
        return cls(item_id=match["item_id"], label=item.label or "Buy Now")

    async def callback(self, interaction: discord.Interaction) -> None:
        # Ephemeral response keeps the checkout link private to the buyer
        await interaction.response.defer(ephemeral=True)

        http_session: aiohttp.ClientSession = interaction.client.http_session

        payload = {
            "item_id": self.item_id,
            "buyer_discord_id": str(interaction.user.id),
            "buyer_username": str(interaction.user),
            "guild_id": str(interaction.guild_id) if interaction.guild_id else "",
            "channel_id": str(interaction.channel_id) if interaction.channel_id else "",
            "message_id": str(interaction.message.id) if interaction.message else "",
        }

        try:
            async with http_session.post(
                CREATE_CHECKOUT_ENDPOINT,
                json=payload,
                timeout=aiohttp.ClientTimeout(total=10),
            ) as resp:
                data = await resp.json(content_type=None)
                if resp.status != 200 or not data.get("success", True):
                    err_msg = data.get("error", f"Checkout failed (status {resp.status})")
                    await interaction.followup.send(
                        f"Unable to start checkout for `{self.item_id}`: `{err_msg}`",
                        ephemeral=True,
                    )
                    return
        except aiohttp.ClientError as exc:
            await interaction.followup.send(
                f"Could not reach checkout service: `{exc}`",
                ephemeral=True,
            )
            return

        checkout_url = data.get("checkout_url") or data.get("url")
        if not checkout_url:
            await interaction.followup.send(
                "Checkout session created, but no checkout URL was returned.",
                ephemeral=True,
            )
            return

        link_view = discord.ui.View()
        link_view.add_item(
            discord.ui.Button(
                label="Complete Checkout",
                style=discord.ButtonStyle.link,
                url=checkout_url,
            )
        )

        await interaction.followup.send(
            f"Your checkout link for item `{self.item_id}` is ready:",
            view=link_view,
            ephemeral=True,
        )
