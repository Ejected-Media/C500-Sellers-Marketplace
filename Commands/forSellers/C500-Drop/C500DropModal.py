import os
import aiohttp
import discord

GO_API_BASE_URL = os.getenv("GO_API_BASE_URL", "http://localhost:8080")
CREATE_ITEM_ENDPOINT = f"{GO_API_BASE_URL}/api/internal/create-item"


class BuyItemView(discord.ui.View):
    """Persistent view holding the Buy button keyed by the real Firestore item ID."""

    def __init__(self, item_id: str, formatted_price: str):
        super().__init__(timeout=None)
        buy_button = discord.ui.Button(
            label=f"Buy Now ({formatted_price})",
            style=discord.ButtonStyle.success,
            custom_id=f"buy_btn:{item_id}",
        )
        self.add_item(buy_button)


class C500DropModal(discord.ui.Modal, title="Create C500 Drop"):
    item_title = discord.ui.TextInput(
        label="Item Title",
        placeholder="e.g., HoneyBun Custom Board or Clack!PHX Keycap Set",
        max_length=100,
        required=True,
    )
    price_string = discord.ui.TextInput(
        label="Price (USD)",
        placeholder="e.g., 450.00",
        max_length=20,
        required=True,
    )
    image_url = discord.ui.TextInput(
        label="Image URL",
        placeholder="https://...",
        max_length=500,
        required=True,
    )
    guild_tag = discord.ui.TextInput(
        label="Guild Tag",
        placeholder="builder or artisan",
        default="builder",
        max_length=32,
        required=False,
    )
    description = discord.ui.TextInput(
        label="Description",
        style=discord.TextStyle.paragraph,
        placeholder="Specs, switches/plate/layout notes, or shipping details...",
        max_length=1000,
        required=True,
    )

    def __init__(self, http_session: aiohttp.ClientSession, drop_channel_id: int | None = None):
        super().__init__()
        self.http_session = http_session
        self.drop_channel_id = drop_channel_id

    async def on_submit(self, interaction: discord.Interaction) -> None:
        await interaction.response.defer(ephemeral=True)

        payload = {
            "builder_discord_id": str(interaction.user.id),
            "title": self.item_title.value.strip(),
            "description": self.description.value.strip(),
            "image_url": self.image_url.value.strip(),
            "price_string": self.price_string.value.strip(),
            "guild_tag": (self.guild_tag.value or "builder").strip(),
        }

        try:
            async with self.http_session.post(
                CREATE_ITEM_ENDPOINT,
                json=payload,
                timeout=aiohttp.ClientTimeout(total=10),
            ) as resp:
                data = await resp.json(content_type=None)
                if resp.status != 200 or not data.get("success"):
                    err_msg = data.get("error", f"Backend returned status {resp.status}")
                    await interaction.followup.send(
                        f"Could not create drop: `{err_msg}`",
                        ephemeral=True,
                    )
                    return
        except aiohttp.ClientError as exc:
            await interaction.followup.send(
                f"Failed to reach Go backend at `{CREATE_ITEM_ENDPOINT}`: `{exc}`",
                ephemeral=True,
            )
            return

        item_id = data["item_id"]
        formatted_price = data.get("formatted_price", payload["price_string"])

        embed = discord.Embed(
            title=payload["title"],
            description=payload["description"],
            color=discord.Color.teal(),
        )
        embed.add_field(name="Price", value=formatted_price, inline=True)
        embed.add_field(name="Guild", value=payload["guild_tag"], inline=True)
        embed.add_field(name="Item ID", value=f"`{item_id}`", inline=False)
        embed.set_image(url=payload["image_url"])
        embed.set_footer(text=f"Builder: {interaction.user.display_name}")

        view = BuyItemView(item_id=item_id, formatted_price=formatted_price)

        target_channel = (
            interaction.client.get_channel(self.drop_channel_id)
            if self.drop_channel_id
            else interaction.channel
        )
        if target_channel is None:
            await interaction.followup.send(
                f"Item `{item_id}` saved in Firestore, but target channel was not found.",
                ephemeral=True,
            )
            return

        await target_channel.send(embed=embed, view=view)
        await interaction.followup.send(
            f"Drop published with Firestore ID `{item_id}`.",
            ephemeral=True,
        )
