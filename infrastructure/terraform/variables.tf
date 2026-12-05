variable "aws_region" {
  description = "AWS region to deploy PulseNote resources into."
  type        = string
  default     = "ap-south-1"
}

variable "project_name" {
  description = "Base name prefix for AWS resources and tags."
  type        = string
  default     = "pulse-note"
}

variable "instance_type" {
  description = "x86_64 EC2 instance type (matches linux/amd64 Docker image)."
  type        = string
  default     = "t3.micro"
}

variable "vpc_cidr" {
  description = "CIDR block for the dedicated VPC."
  type        = string
  default     = "10.0.0.0/16"
}

variable "public_subnet_cidr" {
  description = "CIDR block for the public subnet."
  type        = string
  default     = "10.0.1.0/24"
}

variable "allowed_ssh_cidr" {
  description = "CIDR block permitted for SSH access on port 22."
  type        = string
  default     = "0.0.0.0/0"
}

variable "root_volume_size" {
  description = "Size of the encrypted gp3 root EBS volume in GiB."
  type        = number
  default     = 20
}

variable "public_key_path" {
  description = "Path to the SSH public key file registered with EC2."
  type        = string
  default     = "../.ssh/pulse-note.pub"
}

variable "ssh_public_key" {
  description = "Optional inline SSH public key string (overrides public_key_path when non-empty)."
  type        = string
  default     = ""
}
