# Deployment setup

Every push to `main` runs the tests, pushes the backend and frontend images to GHCR and
deploys them to the home server over Tailscale. If the new version is unhealthy, the
previous one is restored.

Do steps 1–4 once, **before** the first push to `main`.
Replace `SERVER_IP` with the server's Tailscale IP and `YOU` with your user on the server.

## 1. Prepare the server

First add `APP_PASSWORD=` to `.env`, followed by the output of `openssl rand -hex 24`. This is
the password for the web page, and the frontend does not start without it.

On the Mac, from the project folder, create a key only for deploys and copy the files over:

```bash
ssh-keygen -t ed25519 -N "" -C bus-backend-deploy -f ~/.ssh/bus_deploy
scp deploy/compose.yml deploy/deploy.sh .env ~/.ssh/bus_deploy.pub YOU@SERVER_IP:/tmp/
```

On the server:

```bash
sudo useradd --create-home --shell /bin/bash --groups docker deploy
sudo install -d -o deploy -g deploy -m 755 /opt/bus-backend
sudo install -o deploy -g deploy -m 755 /tmp/deploy.sh /opt/bus-backend/deploy.sh
sudo install -o deploy -g deploy -m 644 /tmp/compose.yml /opt/bus-backend/compose.yml
sudo install -o deploy -g deploy -m 600 /tmp/.env /opt/bus-backend/.env
sudo install -d -o deploy -g deploy -m 700 /home/deploy/.ssh
echo "restrict,command=\"/opt/bus-backend/deploy.sh\" $(cat /tmp/bus_deploy.pub)" | sudo tee /home/deploy/.ssh/authorized_keys
sudo chown deploy:deploy /home/deploy/.ssh/authorized_keys
sudo chmod 600 /home/deploy/.ssh/authorized_keys
rm /tmp/deploy.sh /tmp/compose.yml /tmp/.env /tmp/bus_deploy.pub
```

Check it from the Mac. This should print `usage: deploy <40-character commit SHA>`, not a shell:

```bash
ssh -i ~/.ssh/bus_deploy -o IdentitiesOnly=yes deploy@SERVER_IP hello
```

If you get a shell or a Tailscale message, Tailscale SSH is handling the connection and
skipping the restriction. Turn it off on the server with `sudo tailscale set --ssh=false`.

Because the server is a laptop:

- Turn off sleep, including on lid close. With systemd, set `HandleLidSwitch=ignore` in
  `/etc/systemd/logind.conf` and reboot.
- Reserve a fixed Wi-Fi IP for it in the router; the ESP32 uses that address.
- Do not forward port 8080 in the router. The API has no login.

## 2. Let GitHub into Tailscale

In the [access controls](https://console.tailscale.com/admin/acls), add the tag and a rule
that only allows SSH to the server:

```json
"tagOwners": { "tag:ci": ["autogroup:admin"] },
"grants": [
  { "src": ["autogroup:member"], "dst": ["*"], "ip": ["*"] },
  { "src": ["tag:ci"], "dst": ["SERVER_IP"], "ip": ["tcp:22"] }
]
```

Merge this into the existing policy. The default rule has `"src": ["*"]`, which would let
GitHub reach every device, so change it to `autogroup:member` as above. If you already use
tagged devices, they need their own rule.

Then in [Trust credentials](https://console.tailscale.com/admin/settings/trust-credentials),
choose **Credential → OpenID Connect**:

- Issuer: GitHub
- Subject: `repo:Nicholas1811@62144989/Bus-Hardware-Project@1509568844:ref:refs/heads/main`
- Scope: Auth Keys → Write, with the tag `tag:ci`

Keep the client ID and audience it shows for the next step.

## 3. Add the GitHub secrets

On the Mac, from the project folder. The first three commands ask for the value:

```bash
gh secret set DEPLOY_HOST            # SERVER_IP
gh secret set TS_OAUTH_CLIENT_ID     # client ID from step 2
gh secret set TS_AUDIENCE            # audience from step 2
gh secret set DEPLOY_SSH_KEY < ~/.ssh/bus_deploy
ssh-keyscan -t ed25519 SERVER_IP | gh secret set DEPLOY_KNOWN_HOSTS
```

## 4. First deploy

1. Push to `main`. The deploy job fails the first time because new GHCR images are private.
2. On GitHub, open your profile → Packages. For both `bus-backend` and `bus-frontend`, open
   Package settings and change the visibility to public.
3. Re-run the failed job.
4. Check `http://SERVER_IP:8080/health`.

## 5. Put the frontend on the web

The page runs on port 8081, which only the server itself can reach. Tailscale Funnel gives
it a public HTTPS address without opening the router. Every API call on it needs a password.

If the server was set up before the frontend existed, do steps 1–3 first, and steps 1 and 2
**before** pushing. On a new server, go straight to step 4.

1. On the Mac, from the project folder:

   ```bash
   scp deploy/compose.yml deploy/deploy.sh YOU@SERVER_IP:/tmp/
   ```

2. On the server, install the files and create the password. The last command prints it, so
   save it in your password manager:

   ```bash
   sudo install -o deploy -g deploy -m 755 /tmp/deploy.sh /opt/bus-backend/deploy.sh
   sudo install -o deploy -g deploy -m 644 /tmp/compose.yml /opt/bus-backend/compose.yml
   sudo sed -i -e '$a\' /opt/bus-backend/.env
   echo "APP_PASSWORD=$(openssl rand -hex 24)" | sudo tee -a /opt/bus-backend/.env
   ```

3. Push to `main`. The first deploy fails until `bus-frontend` is public, as in section 4.
   The running backend is not affected. Make the image public and re-run the job.
4. On the server, turn on Funnel. If it prints a link, open it to allow Funnel and HTTPS:

   ```bash
   sudo tailscale funnel --bg 8081
   ```

It prints the public address, and keeps working after a reboot. To take the page off the
web, run `sudo tailscale funnel reset`; this clears every Funnel on the server.

The server's name becomes part of the public address and appears in public certificate logs,
so rename it in Tailscale first if it is personal. Never point Funnel at port 8080, which has
no password.

## Day to day

Run these on the server in `/opt/bus-backend`.

| Task | How |
|---|---|
| Change a variable | `sudo nano .env`, then `sudo docker compose up -d` (`restart` keeps the old values) |
| See logs | `sudo docker compose logs --tail 100` |
| Go back to an older version | `sudo -u deploy ./deploy.sh deploy FULL_COMMIT_SHA` (only versions that include the frontend) |
| Change the web password | Edit `APP_PASSWORD` in `.env`, then `sudo docker compose up -d` |
| Add a new variable | Add it to the server's `.env` before pushing code that needs it |
| Change `compose.yml` or `deploy.sh` | Copy the new file to the server; deploys only update the image |
