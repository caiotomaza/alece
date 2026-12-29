import alece_importador.smart  # noqa: F401 - ensure PyInstaller bundles smart analyzer
from alece_importador.__main__ import main

if __name__ == "__main__":
    raise SystemExit(main())
