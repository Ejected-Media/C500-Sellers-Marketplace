class C500Bot(commands.Bot):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.http_session: aiohttp.ClientSession | None = None
        self._runner: web.AppRunner | None = None

    async def setup_hook(self) -> None:
        self.http_session = aiohttp.ClientSession()
        self.add_dynamic_items(BuyButton)

        app = create_sold_webhook_app(self)
        self._runner = web.AppRunner(app)
        await self._runner.setup()
        site = web.TCPSite(self._runner, host="0.0.0.0", port=SOLD_SYNC_PORT)
        await site.start()

    async def close(self) -> None:
        if self._runner:
            await self._runner.cleanup()
        if self.http_session and not self.http_session.closed:
            await self.http_session.close()
        await super().close()
