
Yes. The missing piece is not a workflow change; it is a runner registration on the prod host.

deploy.yml already asks for prod. pines-auth just needs a runner on the prod box with labels including prod.

Use this on the prod runner host 13.51.176.113.

1. Get a registration token
Run this anywhere gh is authenticated with admin access to WebBeds/pines-auth:

REG_TOKEN=$(gh api \
  -X POST repos/WebBeds/pines-auth/actions/runners/registration-token \
  --jq .token)

echo "$REG_TOKEN"
2. Install a dedicated pines-auth runner on the prod host
On the prod EC2:

mkdir -p /home/ubuntu/actions-runner-pines-auth
cd /home/ubuntu/actions-runner-pines-auth

curl -L -o actions-runner-linux-x64-2.332.0.tar.gz \
  https://github.com/actions/runner/releases/download/v2.332.0/actions-runner-linux-x64-2.332.0.tar.gz

tar xzf actions-runner-linux-x64-2.332.0.tar.gz
chown -R ubuntu:ubuntu /home/ubuntu/actions-runner-pines-auth
3. Register it with prod labels
Still on the prod EC2, as ubuntu:

cd /home/ubuntu/actions-runner-pines-auth

./config.sh \
  --url https://github.com/WebBeds/pines-auth \
  --token "$REG_TOKEN" \
  --name pines-auth-runner-prod \
  --labels self-hosted,Linux,X64,security,prod \
  --work _work \
  --unattended \
  --replace
Use a unique name like pines-auth-runner-prod. Do not reuse pines-auth-runner, because that name is already used on stage.

4. Install and start the service

cd /home/ubuntu/actions-runner-pines-auth
sudo ./svc.sh install ubuntu
sudo ./svc.sh start
5. Verify from GitHub
Run anywhere with gh auth:

gh api repos/WebBeds/pines-auth/actions/runners \
  --jq '.runners[] | select(.name=="pines-auth-runner-prod") | {name,status,busy,labels:[.labels[].name]}'
Expected:

{
  "name": "pines-auth-runner-prod",
  "status": "online",
  "busy": false,
  "labels": ["self-hosted","Linux","X64","security","prod"]
}
6. Test
Re-run the deploy workflow with environment=prod.

Optional but recommended
Copy the cleanup script to that prod host too:

scp scripts/cleanup-runner.sh ubuntu@13.51.176.113:/home/ubuntu/cleanup-runner.sh
ssh ubuntu@13.51.176.113 'chmod +x /home/ubuntu/cleanup-runner.sh && (sudo crontab -l 2>/dev/null; echo "0 2 * * * /home/ubuntu/cleanup-runner.sh >> /home/ubuntu/cleanup.log 2>&1") | sudo crontab -'
If you want, I can also give you:

the exact commands to check whether the prod host already has an ipranger runner installed
a small systemd unit matching your existing github-runner-pines-auth.service naming instead of svc.sh’s default service name
