output "cluster_name" {
  description = "EKS cluster name; feed it to `aws eks update-kubeconfig`."
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS API server endpoint."
  value       = module.eks.cluster_endpoint
}

output "database_endpoint" {
  description = "RDS endpoint."
  value       = aws_db_instance.postgres.address
}

output "database_secret_arn" {
  description = "Secrets Manager entry holding the connection string."
  value       = aws_secretsmanager_secret.db.arn
}

output "ecr_repositories" {
  description = "Image repositories, by component."
  value       = { for k, v in aws_ecr_repository.this : k => v.repository_url }
}
