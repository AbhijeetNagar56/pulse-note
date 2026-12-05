output "instance_id" {
  description = "ID of the PulseNote EC2 instance."
  value       = aws_instance.app.id
}

output "public_ip" {
  description = "Public IPv4 address of the PulseNote EC2 instance."
  value       = aws_instance.app.public_ip
}

output "public_dns" {
  description = "Public DNS hostname of the PulseNote EC2 instance."
  value       = aws_instance.app.public_dns
}

output "app_url" {
  description = "Public HTTP URL on port 80."
  value       = "http://${aws_instance.app.public_ip}"
}

output "app_direct_url" {
  description = "Public HTTP URL directly on container host port 8080."
  value       = "http://${aws_instance.app.public_ip}:8080"
}
