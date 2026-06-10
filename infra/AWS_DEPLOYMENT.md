# Hosting Custom Godbolt on AWS

Because this project requires the worker node to spin up dynamic, isolated containers for code execution, the worker needs access to the host's Docker socket (`/var/run/docker.sock`). 

The simplest and most cost-effective way to host this architecture on AWS is using a single **Amazon EC2 (Elastic Compute Cloud)** instance.

## Step 1: Launch an EC2 Instance
1. Log in to the [AWS Management Console](https://console.aws.amazon.com/ec2/).
2. Navigate to **EC2 > Instances** and click **Launch Instances**.
3. **Name:** `fake-godbolt-server`
4. **OS Images (AMI):** Select **Ubuntu 22.04 LTS**.
5. **Instance Type:** Select `t3.small` (or `t2.micro`/`t3.micro` if you want the strict AWS Free Tier). *Note: Because these instance types have limited RAM (1GB - 2GB), we will automatically configure a Swap File in the next step so heavy compilers like Java, Kotlin, and Swift do not crash your server.*
6. **Key Pair:** Create a new key pair (e.g., `godbolt-key.pem`) and download it. You will need this to SSH into the server.
7. **Network Settings:**
   * Allow SSH traffic from Anywhere (Port 22).
   * Allow HTTP traffic from the internet (Port 80) - *This is for the frontend*.
8. **Storage:** Increase the EBS volume to at least **30 GB** (Docker images for compilers can take up a lot of space).

## Step 2: Add Startup Script (User Data)
Scroll down to **Advanced Details**, find the **User data** text box at the very bottom, and paste this script. This will automatically install Docker and Docker-Compose when the server starts:

```bash
#!/bin/bash
# Create a 4GB Swap file to prevent Out of Memory errors on t3.small/micro
fallocate -l 4G /swapfile
chmod 600 /swapfile
mkswap /swapfile
swapon /swapfile
echo '/swapfile none swap sw 0 0' | tee -a /etc/fstab

# Update system
apt-get update -y

# Install Docker
curl -fsSL https://get.docker.com -o get-docker.sh
sh get-docker.sh

# Add ubuntu user to docker group
usermod -aG docker ubuntu

# Install Docker Compose plugin
apt-get install -y docker-compose-plugin
```
Click **Launch Instance**.

## Step 3: Copy Your Project to AWS
Once the instance is running, find its **Public IPv4 address** in the AWS console (e.g., `192.168.1.50`).

Open a terminal on your local machine and use `scp` to copy the project folder to the EC2 instance:
```bash
# Navigate to the parent directory of your project
cd c:\Users\GANESH KUMAR\Downloads\System\..\

# Copy the entire system folder to the EC2 instance
scp -i "path/to/godbolt-key.pem" -r System ubuntu@<YOUR_EC2_PUBLIC_IP>:/home/ubuntu/
```

## Step 4: Start the Services on AWS
SSH into the EC2 instance using your terminal:
```bash
ssh -i "path/to/godbolt-key.pem" ubuntu@<YOUR_EC2_PUBLIC_IP>
```

Navigate into the compose directory and start the application:
```bash
cd System/infra/compose
sudo docker compose up -d --build
```
*Note: The frontend operates on port 80 via Nginx (which routes to the frontend and API), so the app will be accessible directly on the server's IP address.*

## Step 5: Test Your Live App
Open your web browser and navigate to your EC2 instance's Public IP address:
`http://<YOUR_EC2_PUBLIC_IP>`

You should now see the Fake Godbolt UI live on the internet!