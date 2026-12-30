# mfsbsd configuration for the APU2

These are the configuration files I used to build a custom [mfsbsd](https://github.com/mmatuska/mfsbsd) image: a small FreeBSD system that runs entirely from RAM. It boots a PC Engines APU2 from an SD card, with a serial console and SSH access.

The full walkthrough is on my blog: **[Home lab with NanoBSD, booting the APU2 with mfsbsd - 1](https://www.jorge-sanchez.net/posts/localenvironment/1/)**.

## Files

| File | What it does |
|------|--------------|
| `authorized_keys` | Public SSH keys allowed to log in as `root`. |
| `boot.config` | Sends the early boot output to the serial port at 115200 baud. |
| `loader.conf` | Sets up the serial console, boot options, `root` password and mfsbsd's own settings. |
| `rc.conf` | Enables SSH and gives `igb0` the static address `192.168.1.1`. |

## Before you build

- **Replace `authorized_keys` with your own public key.** The one here is mine, and leaving it in would give me `root` access to your machine.
- **Change `ROOT_PASSWORD`** in `loader.conf`, and don't commit your real password.
- **Adjust the IP address** in `rc.conf` to match your network.

## Usage

You need a FreeBSD machine, plus `base.txz` and `kernel.txz` from the FreeBSD release you want to use (I used 15.2-RELEASE for amd64). The commands below assume this layout:

```
.
├── dist/               # base.txz and kernel.txz
├── localenvironment/   # this repository
└── mfsbsd/             # the mfsbsd project
```

Copy the edited files into mfsbsd's `conf/` directory and build the image:

```sh
git clone https://github.com/mmatuska/mfsbsd.git
cd localenvironment/mfsbsd
cp authorized_keys boot.config loader.conf rc.conf ../../mfsbsd/conf/
cd ../../mfsbsd
sudo make BASE=../dist/
```

If you change the configuration later, copy the files again and run `sudo make clean` before rebuilding. Otherwise, the changes won't make it into the image.

The [blog post](https://www.jorge-sanchez.net/posts/localenvironment/1/) covers the rest: downloading the FreeBSD files, writing the image to the SD card, connecting over serial and fixing the problems I ran into.
