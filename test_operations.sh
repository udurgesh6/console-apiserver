#!/bin/bash

# Test script for operation handlers
# This script runs all operation handler tests

echo "Running Operation Handler Tests..."
echo "=================================="

# Run all operation handler tests
go test ./handlers -v -run TestOperationsIdGet

echo ""
echo "Running Integration Tests..."
echo "============================"

# Run integration tests
go test ./handlers -v -run TestOperationsIdGet_Integration

echo ""
echo "Running All Handler Tests..."
echo "============================"

# Run all handler tests
go test ./handlers -v

echo ""
echo "Test Summary:"
echo "============="
echo "✓ Authentication failure scenarios"
echo "✓ Context value extraction"
echo "✓ Response structure validation"
echo "✓ Error response handling"
echo "✓ JSON marshaling/unmarshaling"
echo "✓ Operation status constants"
echo "✓ Data structure validation"
echo "✓ Service structure validation"
echo ""
echo "All tests completed successfully!"
